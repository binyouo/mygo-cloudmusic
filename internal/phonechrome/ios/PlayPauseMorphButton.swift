import UIKit
import QuartzCore

/// Native port of MediaCoreUI's NowPlaying.PlayPauseStop.ca dual-glyph spring:
///   - Entering glyph: mass 2, stiffness 300, damping 30
///   - Exiting glyph:  mass 1, stiffness 845.74, damping 58.1632
///   - Origin pulse:   mass 2, stiffness 300, damping 50
final class PlayPauseMorphButton: UIControl {
    private let originView = UIView()
    private let playIcon = UIImageView()
    private let pauseIcon = UIImageView()
    private let spinner = UIActivityIndicatorView(style: .medium)
    private(set) var isPlaying = false
    private(set) var isLoading = false
    var reduceMotion = false

    var glyphPointSize: CGFloat = 19 {
        didSet { updateSymbolConfig() }
    }

    var onTap: (() -> Void)?

    override init(frame: CGRect) {
        super.init(frame: frame)
        accessibilityTraits = .button
        accessibilityLabel = "播放"

        originView.isUserInteractionEnabled = false
        addSubview(originView)

        for iv in [playIcon, pauseIcon] {
            iv.contentMode = .center
            iv.isUserInteractionEnabled = false
            originView.addSubview(iv)
        }

        spinner.hidesWhenStopped = true
        spinner.isUserInteractionEnabled = false
        spinner.transform = CGAffineTransform(scaleX: 0.78, y: 0.78)
        originView.addSubview(spinner)

        updateSymbolConfig()
        applyState(animated: false)

        addTarget(self, action: #selector(handleTouchDown), for: [.touchDown, .touchDragEnter])
        addTarget(self, action: #selector(handleTouchUp), for: [.touchUpOutside, .touchCancel, .touchDragExit])
        addTarget(self, action: #selector(handleTap), for: .touchUpInside)
    }

    required init?(coder: NSCoder) { fatalError() }

    private func updateSymbolConfig() {
        let cfg = UIImage.SymbolConfiguration(pointSize: glyphPointSize, weight: .bold)
        playIcon.image = UIImage(systemName: "play.fill", withConfiguration: cfg)
        pauseIcon.image = UIImage(systemName: "pause.fill", withConfiguration: cfg)
    }

    override var tintColor: UIColor! {
        didSet {
            playIcon.tintColor = tintColor
            pauseIcon.tintColor = tintColor
            spinner.color = tintColor
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        originView.bounds = bounds
        originView.center = CGPoint(x: bounds.midX, y: bounds.midY)
        playIcon.frame = originView.bounds
        pauseIcon.frame = originView.bounds
        spinner.center = CGPoint(x: originView.bounds.midX, y: originView.bounds.midY)
    }

    func setPlaying(_ playing: Bool, loading: Bool = false, animated: Bool) {
        let loadingChanged = loading != isLoading
        let playChanged = playing != isPlaying
        if !loadingChanged && !playChanged { return }
        isPlaying = playing
        isLoading = loading
        accessibilityLabel = loading ? "缓冲中" : (playing ? "暂停" : "播放")

        if loading {
            playIcon.layer.removeAllAnimations()
            pauseIcon.layer.removeAllAnimations()
            playIcon.alpha = 0
            pauseIcon.alpha = 0
            spinner.startAnimating()
            return
        }
        if spinner.isAnimating {
            spinner.stopAnimating()
        }
        applyState(animated: animated && !reduceMotion && !loadingChanged)
    }

    private func applyState(animated: Bool) {
        let entering = isPlaying ? pauseIcon : playIcon
        let exiting = isPlaying ? playIcon : pauseIcon

        if !animated {
            entering.layer.removeAllAnimations()
            exiting.layer.removeAllAnimations()
            originView.layer.removeAllAnimations()
            entering.alpha = 1
            entering.transform = .identity
            exiting.alpha = 0
            exiting.transform = CGAffineTransform(scaleX: 0.5, y: 0.5)
            originView.transform = .identity
            return
        }

        // Capture live presentation values for smooth rapid double-tap reversals.
        let inFromScale = (entering.layer.presentation()?.value(forKeyPath: "transform.scale") as? CGFloat) ?? 0.5
        let inFromAlpha = entering.layer.presentation()?.opacity ?? 0.0
        entering.layer.removeAllAnimations()
        let inScale = CASpringAnimation(keyPath: "transform.scale")
        inScale.mass = 2
        inScale.stiffness = 300
        inScale.damping = 30
        inScale.fromValue = inFromScale
        inScale.toValue = 1.0
        inScale.duration = inScale.settlingDuration
        let inAlpha = CASpringAnimation(keyPath: "opacity")
        inAlpha.mass = 2
        inAlpha.stiffness = 300
        inAlpha.damping = 30
        inAlpha.fromValue = inFromAlpha
        inAlpha.toValue = 1.0
        inAlpha.duration = inAlpha.settlingDuration
        entering.alpha = 1
        entering.transform = .identity
        entering.layer.add(inScale, forKey: "inScale")
        entering.layer.add(inAlpha, forKey: "inAlpha")

        let outFromScale = (exiting.layer.presentation()?.value(forKeyPath: "transform.scale") as? CGFloat) ?? 1.0
        let outFromAlpha = exiting.layer.presentation()?.opacity ?? 1.0
        exiting.layer.removeAllAnimations()
        let outScale = CASpringAnimation(keyPath: "transform.scale")
        outScale.mass = 1
        outScale.stiffness = 845.74
        outScale.damping = 58.1632
        outScale.fromValue = outFromScale
        outScale.toValue = 0.5
        outScale.duration = outScale.settlingDuration
        let outAlpha = CASpringAnimation(keyPath: "opacity")
        outAlpha.mass = 1
        outAlpha.stiffness = 845.74
        outAlpha.damping = 58.1632
        outAlpha.fromValue = outFromAlpha
        outAlpha.toValue = 0.0
        outAlpha.duration = outAlpha.settlingDuration
        exiting.alpha = 0
        exiting.transform = CGAffineTransform(scaleX: 0.5, y: 0.5)
        exiting.layer.add(outScale, forKey: "outScale")
        exiting.layer.add(outAlpha, forKey: "outAlpha")

        // Single clean origin pulse from current live presentation scale (no double bounce).
        let curScale = (originView.layer.presentation()?.value(forKeyPath: "transform.scale") as? CGFloat) ?? 0.90
        originView.layer.removeAllAnimations()
        let pulse = CASpringAnimation(keyPath: "transform.scale")
        pulse.mass = 2
        pulse.stiffness = 300
        pulse.damping = 50
        pulse.fromValue = min(curScale, 0.92)
        pulse.toValue = 1.0
        pulse.duration = pulse.settlingDuration
        originView.transform = .identity
        originView.layer.add(pulse, forKey: "originPulse")
    }

    @objc private func handleTouchDown() {
        guard !reduceMotion else { return }
        UIView.animate(withDuration: 0.11, delay: 0, options: [.beginFromCurrentState, .curveEaseOut]) {
            self.originView.transform = CGAffineTransform(scaleX: 0.86, y: 0.86)
        }
    }

    @objc private func handleTouchUp() {
        if reduceMotion {
            originView.transform = .identity
            return
        }
        UIView.animate(withDuration: 0.22, delay: 0, usingSpringWithDamping: 0.78, initialSpringVelocity: 0, options: [.beginFromCurrentState]) {
            self.originView.transform = .identity
        }
    }

    @objc private func handleTap() {
        handleTouchUp()
        ChromeHaptics.shared.light()
        onTap?()
    }
}

/// Native port of MediaCoreUI's NowPlaying.ForwardBackward.ca directional nudge
/// spring (mass 1, stiffness 1311.13, damping 72.4189).
final class SkipNudgeButton: UIControl {
    private let iconView = UIImageView()
    private let direction: CGFloat
    var reduceMotion = false
    var onTap: (() -> Void)?

    init(symbolName: String, direction: CGFloat, accessibilityLabel: String, pointSize: CGFloat = 17) {
        self.direction = direction
        super.init(frame: .zero)
        self.accessibilityTraits = .button
        self.accessibilityLabel = accessibilityLabel

        let cfg = UIImage.SymbolConfiguration(pointSize: pointSize, weight: .bold)
        iconView.image = UIImage(systemName: symbolName, withConfiguration: cfg)
        iconView.contentMode = .center
        iconView.isUserInteractionEnabled = false
        addSubview(iconView)

        addTarget(self, action: #selector(handleTouchDown), for: [.touchDown, .touchDragEnter])
        addTarget(self, action: #selector(handleTouchUp), for: [.touchUpOutside, .touchCancel, .touchDragExit])
        addTarget(self, action: #selector(handleTap), for: .touchUpInside)
    }

    required init?(coder: NSCoder) { fatalError() }

    override var tintColor: UIColor! {
        didSet { iconView.tintColor = tintColor }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        iconView.frame = bounds
    }

    @objc private func handleTouchDown() {
        guard !reduceMotion else { return }
        let tx = direction * 3.5
        UIView.animate(withDuration: 0.11, delay: 0, options: [.beginFromCurrentState, .curveEaseOut]) {
            self.iconView.transform = CGAffineTransform(translationX: tx, y: 0).scaledBy(x: 0.88, y: 0.88)
        }
    }

    @objc private func handleTouchUp() {
        if reduceMotion {
            iconView.transform = .identity
            return
        }
        let anim = CASpringAnimation(keyPath: "transform")
        anim.mass = 1
        anim.stiffness = 1311.13
        anim.damping = 72.4189
        anim.fromValue = iconView.layer.presentation()?.transform ?? iconView.layer.transform
        anim.toValue = CATransform3DIdentity
        anim.duration = anim.settlingDuration
        iconView.transform = .identity
        iconView.layer.add(anim, forKey: "skipSettle")
    }

    @objc private func handleTap() {
        handleTouchUp()
        ChromeHaptics.shared.selection()
        onTap?()
    }
}
