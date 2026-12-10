import UIKit
import QuartzCore

/// Native port of Apple Music's MarqueeView (MusicApplication constants:
/// marqueeDelay = 3.0s, marqueeScrollRate = 30.0pt/s, dwell = 0.9s,
/// ping-pong CAKeyframeAnimation, and edge feather mask).
/// Properly truncates with tail ellipsis when paused or Reduce Motion is on,
/// and resumes automatically after app foregrounding.
final class MarqueeTitleView: UIView {
    private let label = UILabel()
    private let maskLayer = CAGradientLayer()
    private var fgObserver: NSObjectProtocol?

    private var currentText = ""
    private var textWidth: CGFloat = 0
    private var lastWidth: CGFloat = 0
    private var isMarqueeActive = false

    var reduceMotion = false {
        didSet {
            if oldValue != reduceMotion { restartMarqueeIfNeeded() }
        }
    }
    var paused = false {
        didSet {
            if oldValue != paused { restartMarqueeIfNeeded() }
        }
    }

    var textColor: UIColor {
        get { label.textColor }
        set { label.textColor = newValue }
    }

    var font: UIFont {
        get { label.font }
        set {
            guard label.font != newValue else { return }
            label.font = newValue
            measureAndUpdate()
        }
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        clipsToBounds = true
        isUserInteractionEnabled = false

        label.font = .systemFont(ofSize: 15, weight: .semibold)
        label.lineBreakMode = .byTruncatingTail
        label.numberOfLines = 1
        addSubview(label)

        maskLayer.startPoint = CGPoint(x: 0, y: 0.5)
        maskLayer.endPoint = CGPoint(x: 1, y: 0.5)
        maskLayer.colors = [
            UIColor.clear.cgColor,
            UIColor.black.cgColor,
            UIColor.black.cgColor,
            UIColor.clear.cgColor,
        ]

        fgObserver = NotificationCenter.default.addObserver(
            forName: UIApplication.willEnterForegroundNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            self?.restartMarqueeIfNeeded()
        }
    }

    deinit {
        if let fgObserver { NotificationCenter.default.removeObserver(fgObserver) }
    }

    required init?(coder: NSCoder) { fatalError() }

    func setText(_ text: String) {
        guard text != currentText else { return }
        currentText = text
        label.text = text
        measureAndUpdate()
    }

    private func measureAndUpdate() {
        let sz = (currentText as NSString).size(withAttributes: [.font: label.font as Any])
        textWidth = ceil(sz.width)
        restartMarqueeIfNeeded()
        setNeedsLayout()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let h = max(bounds.height, label.font.lineHeight)
        // Only widen label beyond bounds while actively marqueeing; otherwise
        // constrain to bounds.width so UILabel draws its visible "..." ellipsis.
        let w = isMarqueeActive ? max(textWidth, bounds.width) : bounds.width
        label.frame = CGRect(x: 0, y: (bounds.height - h) * 0.5, width: w, height: h)
        maskLayer.frame = bounds
        if abs(bounds.width - lastWidth) > 0.5 {
            lastWidth = bounds.width
            restartMarqueeIfNeeded()
        }
    }

    override func didMoveToWindow() {
        super.didMoveToWindow()
        if window != nil {
            restartMarqueeIfNeeded()
        } else {
            label.layer.removeAnimation(forKey: "marquee")
        }
    }

    func restartMarqueeIfNeeded() {
        label.layer.removeAnimation(forKey: "marquee")
        let overflow = textWidth - bounds.width
        guard window != nil, !paused, !reduceMotion, bounds.width > 1, overflow > 1.5 else {
            isMarqueeActive = false
            layer.mask = nil
            label.lineBreakMode = .byTruncatingTail
            let h = max(bounds.height, label.font.lineHeight)
            label.frame = CGRect(x: 0, y: (bounds.height - h) * 0.5, width: bounds.width, height: h)
            return
        }
        isMarqueeActive = true
        label.lineBreakMode = .byClipping
        let h = max(bounds.height, label.font.lineHeight)
        label.frame = CGRect(x: 0, y: (bounds.height - h) * 0.5, width: max(textWidth, bounds.width), height: h)

        let fade = min(10.0 / max(bounds.width, 1), 0.14)
        maskLayer.locations = [
            NSNumber(value: 0.0),
            NSNumber(value: Double(fade * 0.65)),
            NSNumber(value: Double(1.0 - fade)),
            NSNumber(value: 1.0),
        ]
        layer.mask = maskLayer

        let initialDelay: CFTimeInterval = 3.0
        let rate: CGFloat = 30.0
        let dwell: CFTimeInterval = 0.9
        let travel = CFTimeInterval(overflow / rate)
        let cycle = 2.0 * travel + 2.0 * dwell

        let t1 = travel / cycle
        let t2 = (travel + dwell) / cycle
        let t3 = (2.0 * travel + dwell) / cycle

        let anim = CAKeyframeAnimation(keyPath: "transform.translation.x")
        anim.values = [0.0, -overflow, -overflow, 0.0, 0.0]
        anim.keyTimes = [
            NSNumber(value: 0.0),
            NSNumber(value: t1),
            NSNumber(value: t2),
            NSNumber(value: t3),
            NSNumber(value: 1.0),
        ]
        let linear = CAMediaTimingFunction(name: .linear)
        anim.timingFunctions = [linear, linear, linear, linear]
        anim.duration = cycle
        anim.beginTime = CACurrentMediaTime() + initialDelay
        anim.repeatCount = .infinity
        anim.isRemovedOnCompletion = false
        label.layer.add(anim, forKey: "marquee")
    }
}
