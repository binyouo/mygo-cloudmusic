import UIKit
import ObjectiveC.runtime

/// Transparent container whose empty areas pass touches directly through to the
/// underlying MyGo Metal SurfaceWindow while interactive glass subviews keep
/// their own touches and gestures.
class PassthroughView: UIView {
    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !isHidden, alpha > 0.01, isUserInteractionEnabled else { return nil }
        for subview in subviews.reversed() {
            guard !subview.isHidden, subview.alpha > 0.01, subview.isUserInteractionEnabled else { continue }
            let local = convert(point, to: subview)
            if let hit = subview.hitTest(local, with: event) {
                return hit
            }
        }
        return nil
    }
}

/// Shared prepared haptic feedback generators so touches get immediate zero-lag ticks.
final class ChromeHaptics {
    static let shared = ChromeHaptics()
    private let lightGen = UIImpactFeedbackGenerator(style: .light)
    private let mediumGen = UIImpactFeedbackGenerator(style: .medium)
    private let selectionGen = UISelectionFeedbackGenerator()

    private init() {
        lightGen.prepare()
        mediumGen.prepare()
        selectionGen.prepare()
    }

    func light() {
        lightGen.impactOccurred()
        lightGen.prepare()
    }

    func medium() {
        mediumGen.impactOccurred()
        mediumGen.prepare()
    }

    func selection() {
        selectionGen.selectionChanged()
        selectionGen.prepare()
    }
}

/// Idempotent value descriptor for a glass surface so unchanged sync frames
/// never destroy & recreate active iOS 26 UIGlassEffect pipelines or interrupt
/// interactive touch-bloom & liquid-fusion animations.
private struct GlassSpecKey: Equatable {
    let clear: Bool
    let interactive: Bool
    let tintRGBA: UInt32
    let hasTint: Bool
    let dark: Bool
    let cornerRadius: Int // rounded to 0.5pt units
    let reduceTransparency: Bool
    let highContrast: Bool
}

private struct ContainerSpecKey: Equatable {
    let spacing: Int // rounded to 0.5pt units
    let reduceTransparency: Bool
}

private var glassSpecAssocKey: UInt8 = 0
private var containerSpecAssocKey: UInt8 = 0

/// Factory helpers for native iOS 26 UIGlassEffect / UIGlassContainerEffect
/// with idempotent updates, proper opaque Reduce Transparency fallbacks,
/// high-contrast rims, and iOS < 26 fallbacks.
enum LiquidGlassFactory {
    static var isAvailable: Bool {
        if #available(iOS 26.0, *) { return true }
        return false
    }

    static func applyContainer(
        to view: UIVisualEffectView,
        spacing: CGFloat = 12,
        reduceTransparency: Bool = false
    ) {
        let effReduce = reduceTransparency || UIAccessibility.isReduceTransparencyEnabled
        let key = ContainerSpecKey(spacing: Int((spacing * 2).rounded()), reduceTransparency: effReduce)
        if let prev = objc_getAssociatedObject(view, &containerSpecAssocKey) as? ContainerSpecKey, prev == key {
            return
        }
        objc_setAssociatedObject(view, &containerSpecAssocKey, key, .OBJC_ASSOCIATION_COPY_NONATOMIC)
        view.backgroundColor = .clear
        if effReduce {
            view.effect = nil
            return
        }
        if #available(iOS 26.0, *) {
            let effect = UIGlassContainerEffect()
            effect.spacing = spacing
            view.effect = effect
        } else {
            view.effect = nil
        }
    }

    static func makeContainerEffect(spacing: CGFloat = 12) -> UIVisualEffect? {
        if UIAccessibility.isReduceTransparencyEnabled { return nil }
        if #available(iOS 26.0, *) {
            let effect = UIGlassContainerEffect()
            effect.spacing = spacing
            return effect
        }
        return nil
    }

    static func makeGlassEffect(
        clear: Bool = false,
        interactive: Bool = true,
        tint: UIColor? = nil,
        dark: Bool = false
    ) -> UIVisualEffect? {
        if UIAccessibility.isReduceTransparencyEnabled { return nil }
        if #available(iOS 26.0, *) {
            let effect = UIGlassEffect(style: clear ? .clear : .regular)
            effect.isInteractive = interactive
            effect.tintColor = tint
            return effect
        }
        return UIBlurEffect(style: dark ? .systemChromeMaterialDark : .systemChromeMaterialLight)
    }

    static func applyGlass(
        to view: UIVisualEffectView,
        clear: Bool = false,
        interactive: Bool = true,
        tint: UIColor? = nil,
        dark: Bool = false,
        cornerRadius: CGFloat,
        reduceTransparency: Bool,
        highContrast: Bool = false
    ) {
        let effReduce = reduceTransparency || UIAccessibility.isReduceTransparencyEnabled
        let effContrast = highContrast || UIAccessibility.isDarkerSystemColorsEnabled
        let tintPacked = packColor(tint)
        let key = GlassSpecKey(
            clear: clear,
            interactive: interactive,
            tintRGBA: tintPacked.rgba,
            hasTint: tintPacked.present,
            dark: dark,
            cornerRadius: Int((cornerRadius * 2).rounded()),
            reduceTransparency: effReduce,
            highContrast: effContrast
        )
        if let prev = objc_getAssociatedObject(view, &glassSpecAssocKey) as? GlassSpecKey, prev == key {
            return
        }
        objc_setAssociatedObject(view, &glassSpecAssocKey, key, .OBJC_ASSOCIATION_COPY_NONATOMIC)

        applyCornerRadius(to: view, radius: cornerRadius)

        if effReduce {
            view.effect = nil
            let base: UIColor
            if clear {
                base = UIColor(red: 0.14, green: 0.14, blue: 0.17, alpha: 1.0)
            } else if dark {
                base = UIColor(red: 0.15, green: 0.15, blue: 0.18, alpha: 1.0)
            } else {
                base = UIColor(red: 0.96, green: 0.96, blue: 0.98, alpha: 1.0)
            }
            if let tint {
                view.backgroundColor = blendOpaque(foreground: tint, over: base)
            } else {
                view.backgroundColor = base
            }
            view.contentView.backgroundColor = .clear
            if effContrast {
                view.layer.borderWidth = 1
                view.layer.borderColor = (dark || clear ? UIColor.white : UIColor.black).withAlphaComponent(0.32).cgColor
            } else {
                view.layer.borderWidth = 0
            }
            return
        }

        view.backgroundColor = .clear
        view.effect = makeGlassEffect(clear: clear, interactive: interactive, tint: tint, dark: dark)
        if #unavailable(iOS 26.0) {
            if let tint {
                view.contentView.backgroundColor = tint.withAlphaComponent(min(0.75, tint.cgColor.alpha))
            } else {
                view.contentView.backgroundColor = .clear
            }
        } else {
            view.contentView.backgroundColor = .clear
        }

        if effContrast {
            view.layer.borderWidth = 1
            view.layer.borderColor = (dark || clear ? UIColor.white : UIColor.black).withAlphaComponent(0.28).cgColor
        } else {
            view.layer.borderWidth = 0
        }
    }

    static func applyCornerRadius(to view: UIVisualEffectView, radius: CGFloat) {
        if #available(iOS 26.0, *) {
            // Native cornerConfiguration preserves iOS 26 Liquid Glass edge
            // highlights and interactive touch-bloom without hard layer clipping.
            view.cornerConfiguration = .corners(radius: .fixed(radius))
            view.clipsToBounds = false
            view.contentView.layer.cornerCurve = .continuous
            view.contentView.layer.cornerRadius = radius
            view.contentView.clipsToBounds = true
        } else {
            view.layer.cornerCurve = .continuous
            view.layer.cornerRadius = radius
            view.clipsToBounds = true
        }
    }

    static func invalidateCache(for view: UIVisualEffectView) {
        objc_setAssociatedObject(view, &glassSpecAssocKey, nil, .OBJC_ASSOCIATION_ASSIGN)
        objc_setAssociatedObject(view, &containerSpecAssocKey, nil, .OBJC_ASSOCIATION_ASSIGN)
    }

    /// Best-effort display corner radius for the expanding Now Playing sheet,
    /// matching Apple Music's UISheetPresentationController displayCornerRadius.
    static func displayCornerRadius(for window: UIWindow?) -> CGFloat {
        if UIDevice.current.userInterfaceIdiom == .pad {
            return 18
        }
        guard let screen = window?.windowScene?.screen ?? window?.screen else { return 47.33 }
        let bottomInset = window?.safeAreaInsets.bottom ?? 0
        if bottomInset <= 0 { return 0 }
        let ratio = min(screen.bounds.width, screen.bounds.height)
        return ratio >= 400 ? 55 : 47.33
    }

    private static func packColor(_ color: UIColor?) -> (present: Bool, rgba: UInt32) {
        guard let color else { return (false, 0) }
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        if !color.getRed(&r, green: &g, blue: &b, alpha: &a) {
            var w: CGFloat = 0
            color.getWhite(&w, alpha: &a)
            r = w; g = w; b = w
        }
        let ri = UInt32(max(0, min(255, (r * 255).rounded())))
        let gi = UInt32(max(0, min(255, (g * 255).rounded())))
        let bi = UInt32(max(0, min(255, (b * 255).rounded())))
        let ai = UInt32(max(0, min(255, (a * 255).rounded())))
        return (true, (ri << 24) | (gi << 16) | (bi << 8) | ai)
    }

    private static func blendOpaque(foreground: UIColor, over background: UIColor) -> UIColor {
        var fr: CGFloat = 0, fg: CGFloat = 0, fb: CGFloat = 0, fa: CGFloat = 1
        var br: CGFloat = 0, bg: CGFloat = 0, bb: CGFloat = 0, ba: CGFloat = 1
        if !foreground.getRed(&fr, green: &fg, blue: &fb, alpha: &fa) {
            var w: CGFloat = 0
            foreground.getWhite(&w, alpha: &fa)
            fr = w; fg = w; fb = w
        }
        if !background.getRed(&br, green: &bg, blue: &bb, alpha: &ba) {
            var w: CGFloat = 0
            background.getWhite(&w, alpha: &ba)
            br = w; bg = w; bb = w
        }
        let inv = 1 - fa
        return UIColor(red: fr * fa + br * inv, green: fg * fa + bg * inv, blue: fb * fa + bb * inv, alpha: 1.0)
    }
}

extension UIColor {
    convenience init(hexString: String, fallback: UIColor = .systemRed) {
        let s = hexString.trimmingCharacters(in: CharacterSet(charactersIn: "# "))
        guard s.count == 6, let val = UInt64(s, radix: 16) else {
            var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 1
            fallback.getRed(&r, green: &g, blue: &b, alpha: &a)
            self.init(red: r, green: g, blue: b, alpha: a)
            return
        }
        let r = CGFloat((val >> 16) & 0xff) / 255.0
        let g = CGFloat((val >> 8) & 0xff) / 255.0
        let b = CGFloat(val & 0xff) / 255.0
        self.init(red: r, green: g, blue: b, alpha: 1.0)
    }
}

/// Asynchronous cover loader with in-memory NSCache so native mini player,
/// anchored menu headers, and shared-element flight artwork render crisply
/// without blocking the main thread.
final class ChromeArtworkCache {
    static let shared = ChromeArtworkCache()

    private let cache = NSCache<NSString, UIImage>()
    private var inFlight: [String: [(UIImage?) -> Void]] = [:]
    private let session: URLSession

    private init() {
        cache.countLimit = 96
        let cfg = URLSessionConfiguration.default
        cfg.requestCachePolicy = .returnCacheDataElseLoad
        cfg.urlCache = URLCache(memoryCapacity: 16 * 1024 * 1024, diskCapacity: 64 * 1024 * 1024)
        session = URLSession(configuration: cfg)
    }

    func cached(key: String) -> UIImage? {
        guard !key.isEmpty else { return nil }
        return cache.object(forKey: key as NSString)
    }

    func storeBase64(_ base64: String, key: String, completion: ((UIImage?) -> Void)? = nil) {
        guard !key.isEmpty, !base64.isEmpty else {
            completion?(nil)
            return
        }
        if let hit = cache.object(forKey: key as NSString) {
            completion?(hit)
            return
        }
        DispatchQueue.global(qos: .userInitiated).async {
            let img: UIImage?
            if let data = Data(base64Encoded: base64) {
                img = UIImage(data: data)
            } else {
                img = nil
            }
            DispatchQueue.main.async {
                if let img {
                    self.cache.setObject(img, forKey: key as NSString)
                }
                completion?(img)
            }
        }
    }

    func load(urlString: String, coverKey: String, completion: @escaping (UIImage?) -> Void) {
        if !coverKey.isEmpty, let hit = cache.object(forKey: coverKey as NSString) {
            completion(hit)
            return
        }
        guard !urlString.isEmpty else {
            completion(nil)
            return
        }
        if let hit = cache.object(forKey: urlString as NSString) {
            completion(hit)
            return
        }
        if inFlight[urlString] != nil {
            inFlight[urlString]?.append(completion)
            return
        }
        guard let url = URL(string: urlString) else {
            completion(nil)
            return
        }
        inFlight[urlString] = [completion]
        session.dataTask(with: url) { [weak self] data, _, _ in
            let img = data.flatMap { UIImage(data: $0) }
            DispatchQueue.main.async {
                guard let self else { return }
                if let img {
                    self.cache.setObject(img, forKey: urlString as NSString)
                }
                let callbacks = self.inFlight.removeValue(forKey: urlString) ?? []
                for cb in callbacks { cb(img) }
            }
        }.resume()
    }
}
