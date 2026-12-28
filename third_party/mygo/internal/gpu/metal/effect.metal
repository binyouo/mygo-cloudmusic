// The head and the tail of an effect's library (scene.Effect): after
// shader.metal with EFFECT defined, the head declares what an effect
// reads, the effect's source follows, then the tail, after the line
// "// effect", draws its instances with it.

// What an effect reads of its instance.
struct Effect {
	float4 rect;  // x, y, width, height in pixels
	float4 radii; // top-left, top-right, bottom-right, bottom-left, circular
	float4 p0, p1, p2, p3, p4;
	float4 area; // where the backdrop's area starts in the frame, and its size in texels
	float down;	 // the size of the squares the backdrop averages
	bool wide;	 // the target keeps colors outside the sRGB gamut, in extended sRGB
	float4 transform0, transform1, transform2;
};

float2 framePoint(Effect e, float2 q) {
	float3 h = float3(dot(e.transform0.xyz, float3(q, 1.0)), dot(e.transform1.xyz, float3(q, 1.0)),
					  dot(float3(e.transform2.xy, 1.0 - 2.0 * e.transform2.z), float3(q, 1.0)));
	return h.xy / h.z;
}

float3 backdropAt(texture2d<float> t, int2 p, int2 size) {
	return t.read(uint2(clamp(p, int2(0), size - 1))).rgb;
}

// sampleBackdrop returns the backdrop at q, in the frame's pixels,
// premultiplied, filtered bilinearly from its texels as
// scene.BackdropImage.Sample does.
float3 sampleBackdrop(texture2d<float> t, Effect e, float2 q) {
	q = framePoint(e, q);
	constexpr sampler backdropSamp(coord::pixel, filter::linear, address::clamp_to_edge);
	float2 u = clamp((q - e.area.xy) / e.down, float2(0.5f), max(e.area.zw - 0.5f, float2(0.5f)));
	return t.sample(backdropSamp, u).rgb;
}

// effect

fragment PSOut effect_ps(VSOut v [[stage_in]], const device Inst *insts [[buffer(0)]],
						 constant float4 &globals [[buffer(1)]], texture2d<float> backdrop [[texture(3)]],
						 texture2d<float> clipTex [[texture(4)]], sampler samp [[sampler(0)]]) {
	Inst i = insts[v.inst];
	Frame fr = frameOf(v, i);
	// The shape's corners are continuous where its radii are negative,
	// which the effect takes as circular.
	Effect e = {i.rect, abs(i.radii), i.inner,	  i.color,			i.color2,	  i.border,
				i.grad, i.uv,		  i.params.z, globals.z > 0.5f, i.transform0, i.transform1, i.transform2};
	float4 res = effect(v.p, e, backdrop) * (localCoverage(v.p, i.rect, i.radii, i.transform0.w, fr) *
											 clipCoverage(v, i, clipTex, samp) * i.params.w);
	return PSOut{res, res.aaaa};
}
