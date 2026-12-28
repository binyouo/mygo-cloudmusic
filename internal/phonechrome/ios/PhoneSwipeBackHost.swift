import UIKit
import QuartzCore

/// Native 120Hz interactive swipe-back transition host on iOS.
///
/// Hosts both the active page (`frontContainer`: main SurfaceWindow + front
/// native UIGlassEffect overlays) and the underlying history page
/// (`previewContainer`: preview SurfaceWindow + preview native UIGlassEffect
/// overlays) as sibling GPU layers beneath the stationary bottom dock.
///
/// Because each page's Metal SurfaceWindow and its native UIGlassEffect overlays
/// share a single parent UIView whose `transform` updates on the UIKit main
/// thread inside one `CATransaction`, interactive drags and spring settles run
/// at 120Hz with zero Go IPC roundtrips and zero relative jitter between Metal
/// and UIKit.
final class PhoneSwipeBackHost: UIView, UIGestureRecognizerDelegate {
    struct State: Equatable {
        var enabled = false
        var routeKey = ""
        var previewKey = ""
        var depth = 0
        var dark = false
        var reduceMotion = false
    }

    var onCommit: (() -> Void)?
    var onCancel: (() -> Void)?
    var onEnterHandoff: (() -> Void)?
    var onGestureSettled: (() -> Void)?

    let previewContainer = UIView()
    let frontContainer = UIView()
    private let previewDimView = UIView()
    private let frontEdgeShadow = SwipeEdgeShadowView()

    private weak var mainSurface: SurfaceWindow?
    private weak var prevSurface: SurfaceWindow?
    private weak var topBarView: PhoneGlassTopBarView?
    private var frontOverlays: [UIView] = []
    private var previewOverlays: [UIView] = []

    private var edgePan: UIScreenEdgePanGestureRecognizer!
    private var bodyPan: UIPanGestureRecognizer!

    private var state = State()
    private var isDragging = false
    private var isAnimatingCommit = false
    private var awaitingCommitHandoff = false
    private var handoffFromRouteKey = ""
    private var panStartX: CGFloat = 0
    private var armed = false
    private var settleAnimator: UIViewPropertyAnimator?
    private var handoffWorkItem: DispatchWorkItem?
    private var handoffSafetyWorkItem: DispatchWorkItem?

    var isAwaitingHandoff: Bool { awaitingCommitHandoff }
    var isFreezeFrontOverlays: Bool { isDragging || isAnimatingCommit }
    var isFreezePreviewOverlays: Bool { isDragging || isAnimatingCommit || awaitingCommitHandoff }

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear

        previewContainer.backgroundColor = UIColor(red: 0.133, green: 0.133, blue: 0.157, alpha: 1)
        previewContainer.isUserInteractionEnabled = false
        previewContainer.accessibilityElementsHidden = true
        previewContainer.isHidden = true
        addSubview(previewContainer)

        previewDimView.backgroundColor = .black
        previewDimView.alpha = 0
        previewDimView.isUserInteractionEnabled = false
        previewContainer.addSubview(previewDimView)

        frontContainer.backgroundColor = .clear
        frontContainer.clipsToBounds = false
        addSubview(frontContainer)

        frontEdgeShadow.gradientLayer.startPoint = CGPoint(x: 0, y: 0.5)
        frontEdgeShadow.gradientLayer.endPoint = CGPoint(x: 1, y: 0.5)
        frontEdgeShadow.gradientLayer.colors = [
            UIColor.black.withAlphaComponent(0.0).cgColor,
            UIColor.black.withAlphaComponent(0.22).cgColor,
        ]
        frontEdgeShadow.alpha = 0
        frontEdgeShadow.isUserInteractionEnabled = false
        frontContainer.addSubview(frontEdgeShadow)

        edgePan = UIScreenEdgePanGestureRecognizer(target: self, action: #selector(handlePan(_:)))
        edgePan.edges = .left
        edgePan.cancelsTouchesInView = true
        edgePan.delaysTouchesBegan = false
        edgePan.delegate = self
        addGestureRecognizer(edgePan)

        bodyPan = UIPanGestureRecognizer(target: self, action: #selector(handlePan(_:)))
        bodyPan.maximumNumberOfTouches = 1
        bodyPan.cancelsTouchesInView = true
        bodyPan.delaysTouchesBegan = false
        bodyPan.delegate = self
        addGestureRecognizer(bodyPan)
    }

    required init?(coder: NSCoder) { fatalError() }

    func configure(
        mainSurface: SurfaceWindow,
        prevSurface: SurfaceWindow?,
        frontSurfaces: UIView,
        frontLibrary: UIView,
        frontTopBar: PhoneGlassTopBarView,
        previewSurfaces: UIView,
        previewLibrary: UIView,
        previewTopBar: UIView
    ) {
        self.mainSurface = mainSurface
        self.prevSurface = prevSurface
        self.topBarView = frontTopBar
        self.frontOverlays = [frontSurfaces, frontLibrary, frontTopBar]
        self.previewOverlays = [previewSurfaces, previewLibrary, previewTopBar]

        if let prevSurface, prevSurface.superview !== previewContainer {
            prevSurface.removeFromSuperview()
            prevSurface.frame = previewContainer.bounds
            prevSurface.autoresizingMask = []
            previewContainer.insertSubview(prevSurface, at: 0)
        }
        for v in previewOverlays {
            if v.superview !== previewContainer {
                v.removeFromSuperview()
                v.frame = previewContainer.bounds
                v.autoresizingMask = []
                previewContainer.insertSubview(v, belowSubview: previewDimView)
            }
        }
        previewContainer.bringSubviewToFront(previewDimView)

        if mainSurface.superview !== frontContainer {
            mainSurface.removeFromSuperview()
            mainSurface.frame = frontContainer.bounds
            mainSurface.autoresizingMask = []
            frontContainer.insertSubview(mainSurface, at: 0)
        }
        for v in frontOverlays {
            if v.superview !== frontContainer {
                v.removeFromSuperview()
                v.frame = frontContainer.bounds
                v.autoresizingMask = []
                frontContainer.addSubview(v)
            }
        }

        setNeedsLayout()
        layoutIfNeeded()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let b = bounds
        let center = CGPoint(x: b.midX, y: b.midY)
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        // Use bounds + center instead of frame so non-identity swipe transforms stay intact.
        previewContainer.bounds = b
        previewContainer.center = center
        frontContainer.bounds = b
        frontContainer.center = center
        frontEdgeShadow.frame = CGRect(x: -18, y: 0, width: 18, height: b.height)
        previewDimView.frame = b
        mainSurface?.frame = b
        prevSurface?.frame = b
        for v in frontOverlays { v.frame = b }
        for v in previewOverlays { v.frame = b }
        CATransaction.commit()
        mainSurface?.reportSize()
        prevSurface?.reportSize()
    }

    override func safeAreaInsetsDidChange() {
        super.safeAreaInsetsDidChange()
        mainSurface?.reportSize()
        prevSurface?.reportSize()
    }

    func apply(_ next: State, frontIsNativeUIKit: Bool = false) {
        let old = state
        state = next
        previewContainer.backgroundColor = next.dark
            ? UIColor(red: 0.133, green: 0.133, blue: 0.157, alpha: 1)
            : .systemBackground

        if awaitingCommitHandoff {
            if next.routeKey != handoffFromRouteKey && handoffWorkItem == nil {
                // Go has popped the route and is rendering frontContainer at .identity
                // behind previewContainer. When the destination is native UIKit (我的),
                // it is already rendered synchronously; when it is a Metal page, trigger
                // a frame and wait ~110ms while previewContainer stays seamlessly on top
                // so mainSurface presents its fresh drawable before swapping to front.
                if !frontIsNativeUIKit {
                    mainSurface?.requestFrame()
                }
                let delay: TimeInterval = frontIsNativeUIKit ? 0.018 : 0.110
                let work = DispatchWorkItem { [weak self] in
                    self?.finishCommitHandoff()
                }
                handoffWorkItem = work
                DispatchQueue.main.asyncAfter(deadline: .now() + delay, execute: work)
            }
            return
        }

        if !isDragging && !isAnimatingCommit {
            if old.routeKey != next.routeKey || !next.enabled {
                resetToRest()
            }
            // Keep previewContainer attached behind opaque frontContainer while a back
            // route exists so prevSurface's CAMetalLayer presents its warm drawable
            // BEFORE the user's finger begins a swipe-back gesture.
            previewContainer.isHidden = !next.enabled
            if next.enabled && (old.previewKey != next.previewKey || !old.enabled) {
                prevSurface?.requestFrame()
            }
        } else if !next.enabled && !isAnimatingCommit {
            // A modal, Now Playing, or programmatic tab switch interrupted an active drag.
            cancelImmediately()
        }
    }

    /// Animates a programmatic Back-button pop through the same 120Hz dual-surface
    /// host so tapping "< 返回" gets identical zero-jitter motion.
    @discardableResult
    func popAnimated() -> Bool {
        guard state.enabled, prevSurface != nil, !isDragging, !isAnimatingCommit, !awaitingCommitHandoff else {
            return false
        }
        settleAnimator?.stopAnimation(true)
        settleAnimator = nil
        bringSubviewToFront(frontContainer)
        previewContainer.isHidden = false
        applyProgress(0)
        animateSettle(commit: true, fromTX: 0, velocityX: 0)
        return true
    }

    // MARK: - UIGestureRecognizerDelegate

    override func gestureRecognizerShouldBegin(_ gr: UIGestureRecognizer) -> Bool {
        guard gr === edgePan || gr === bodyPan else {
            return super.gestureRecognizerShouldBegin(gr)
        }
        guard state.enabled, prevSurface != nil, !isAnimatingCommit, !awaitingCommitHandoff else {
            return false
        }
        guard let pan = gr as? UIPanGestureRecognizer else { return false }
        let vel = pan.velocity(in: self)
        let loc = pan.location(in: self)
        if gr === edgePan {
            return vel.x >= 0 && vel.x >= abs(vel.y) * 0.6
        }
        // Keep left bezel owned exclusively by edgePan without stalling bodyPan on require(toFail:).
        if loc.x <= 28 {
            return false
        }
        if let topBar = topBarView, topBar.containsInteractiveSegment(at: pan.location(in: topBar)) {
            return false
        }
        return vel.x > 35 && vel.x > abs(vel.y) * 1.5
    }

    func gestureRecognizer(_ gr: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool {
        return false
    }

    // MARK: - Interactive Pan Handling

    @objc private func handlePan(_ gr: UIPanGestureRecognizer) {
        let w = max(1, bounds.width)
        switch gr.state {
        case .began:
            if let anim = settleAnimator, !isAnimatingCommit {
                let liveTX = frontContainer.layer.presentation()?.affineTransform().tx ?? frontContainer.transform.tx
                anim.stopAnimation(true)
                settleAnimator = nil
                panStartX = max(0, min(w, liveTX))
                applyProgress(panStartX / w)
            } else {
                panStartX = 0
            }
            isDragging = true
            armed = panStartX >= w * 0.30
            gr.setTranslation(.zero, in: self)
            bringSubviewToFront(frontContainer)
            previewContainer.isHidden = false
            applyProgress(panStartX / w)

        case .changed:
            guard isDragging else { return }
            let tx = max(0, min(w, panStartX + gr.translation(in: self).x))
            let p = tx / w
            if !armed && p >= 0.30 {
                armed = true
                ChromeHaptics.shared.selection()
            } else if armed && p < 0.26 {
                armed = false
            }
            applyProgress(p)

        case .ended, .cancelled, .failed:
            guard isDragging else { return }
            isDragging = false
            armed = false
            let tx = max(0, min(w, panStartX + gr.translation(in: self).x))
            let velX = gr.velocity(in: self).x
            let projected = tx + velX * 0.18
            let commit = (gr.state == .ended) && tx >= 28 && (tx >= w * 0.30 || projected >= w * 0.32)
            animateSettle(commit: commit, fromTX: tx, velocityX: velX)

        default:
            break
        }
    }

    private func applyProgress(_ rawP: CGFloat) {
        let p = max(0, min(1, rawP))
        let w = max(1, bounds.width)
        let tx = w * p
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        frontContainer.transform = tx > 0.01 ? CGAffineTransform(translationX: tx, y: 0) : .identity
        frontEdgeShadow.alpha = 1 - p
        if state.reduceMotion {
            previewContainer.transform = .identity
            previewDimView.alpha = 0
        } else {
            let prevTX = -w * 0.24 * (1 - p)
            previewContainer.transform = abs(prevTX) > 0.01 ? CGAffineTransform(translationX: prevTX, y: 0) : .identity
            previewDimView.alpha = 0.14 * (1 - p)
        }
        CATransaction.commit()
    }

    private func animateSettle(commit: Bool, fromTX: CGFloat, velocityX: CGFloat) {
        let w = max(1, bounds.width)
        isAnimatingCommit = commit
        settleAnimator?.stopAnimation(true)
        settleAnimator = nil

        let targetP: CGFloat = commit ? 1 : 0
        if state.reduceMotion {
            applyProgress(targetP)
            completeSettle(commit: commit)
            return
        }

        let targetTX: CGFloat = commit ? w : 0
        let remaining = max(1, abs(targetTX - fromTX))
        let normVel = max(-4, min(12, velocityX / remaining))
        let timing = UISpringTimingParameters(dampingRatio: 1.0, initialVelocity: CGVector(dx: normVel, dy: 0))
        let anim = UIViewPropertyAnimator(duration: 0.24, timingParameters: timing)
        anim.addAnimations {
            self.frontContainer.transform = commit ? CGAffineTransform(translationX: w, y: 0) : .identity
            self.frontEdgeShadow.alpha = commit ? 0 : 1
            self.previewContainer.transform = commit ? .identity : CGAffineTransform(translationX: -w * 0.24, y: 0)
            self.previewDimView.alpha = commit ? 0 : 0.14
        }
        anim.addCompletion { [weak self] pos in
            guard let self, pos == .end else { return }
            self.settleAnimator = nil
            self.completeSettle(commit: commit)
        }
        settleAnimator = anim
        anim.startAnimation()
    }

    private func completeSettle(commit: Bool) {
        isAnimatingCommit = false
        if !commit {
            resetToRest()
            onCancel?()
            onGestureSettled?()
            return
        }
        // Keep previewContainer visibly locked on top at .identity while immediately
        // returning frontContainer to .identity behind it so mainSurface and front
        // overlays retain full hardware safeAreaInsets (zero 59pt collapse/jump) while
        // Go renders the destination page.
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        previewContainer.isHidden = false
        previewContainer.transform = .identity
        previewDimView.alpha = 0
        bringSubviewToFront(previewContainer)
        frontContainer.transform = .identity
        frontEdgeShadow.alpha = 0
        CATransaction.commit()

        awaitingCommitHandoff = true
        handoffFromRouteKey = state.routeKey
        onEnterHandoff?()
        handoffSafetyWorkItem?.cancel()
        let safety = DispatchWorkItem { [weak self] in
            self?.finishCommitHandoff()
        }
        handoffSafetyWorkItem = safety
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.35, execute: safety)
        onCommit?()
    }

    private func finishCommitHandoff() {
        handoffWorkItem?.cancel()
        handoffWorkItem = nil
        handoffSafetyWorkItem?.cancel()
        handoffSafetyWorkItem = nil
        awaitingCommitHandoff = false
        resetToRest()
        onGestureSettled?()
    }

    private func cancelImmediately() {
        settleAnimator?.stopAnimation(true)
        settleAnimator = nil
        isDragging = false
        isAnimatingCommit = false
        armed = false
        resetToRest()
        onCancel?()
        onGestureSettled?()
    }

    private func resetToRest() {
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        bringSubviewToFront(frontContainer)
        frontContainer.transform = .identity
        frontEdgeShadow.alpha = 0
        previewContainer.isHidden = !state.enabled
        previewContainer.transform = .identity
        previewDimView.alpha = 0
        CATransaction.commit()
    }
}

private final class SwipeEdgeShadowView: UIView {
    override class var layerClass: AnyClass { CAGradientLayer.self }
    var gradientLayer: CAGradientLayer { layer as! CAGradientLayer }
}
