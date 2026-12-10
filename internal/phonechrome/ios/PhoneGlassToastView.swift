import UIKit

/// Floating native iOS 26 Liquid Glass toast mounted at the top of rootView so
/// notifications never hide behind the floating dock, top bar, or Now Playing.
final class PhoneGlassToastView: PassthroughView {
    private let pillGlass = UIVisualEffectView(effect: nil)
    private let label = UILabel()
    private var hideWorkItem: DispatchWorkItem?
    private var darkMode = false
    private var showing = false

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        isUserInteractionEnabled = false

        label.font = .systemFont(ofSize: 13.5, weight: .semibold)
        label.textAlignment = .center
        label.numberOfLines = 2
        pillGlass.contentView.addSubview(label)
        pillGlass.alpha = 0
        pillGlass.isHidden = true
        addSubview(pillGlass)
    }

    required init?(coder: NSCoder) { fatalError() }

    func show(text: String, dark: Bool) {
        guard !text.isEmpty else { return }
        darkMode = dark
        showing = true
        hideWorkItem?.cancel()

        pillGlass.overrideUserInterfaceStyle = dark ? .dark : .light
        label.text = text
        label.textColor = dark ? .white : .label
        LiquidGlassFactory.applyGlass(
            to: pillGlass,
            clear: false,
            interactive: false,
            tint: nil,
            dark: dark,
            cornerRadius: 20,
            reduceTransparency: UIAccessibility.isReduceTransparencyEnabled
        )

        setNeedsLayout()
        layoutIfNeeded()

        pillGlass.isHidden = false
        if UIAccessibility.isReduceMotionEnabled {
            pillGlass.alpha = 1
            pillGlass.transform = .identity
        } else {
            pillGlass.transform = CGAffineTransform(translationX: 0, y: -14).scaledBy(x: 0.94, y: 0.94)
            pillGlass.alpha = 0
            UIView.animate(
                withDuration: 0.34,
                delay: 0,
                usingSpringWithDamping: 0.80,
                initialSpringVelocity: 0.5,
                options: [.beginFromCurrentState]
            ) {
                self.pillGlass.alpha = 1
                self.pillGlass.transform = .identity
            }
        }

        let work = DispatchWorkItem { [weak self] in
            self?.dismiss()
        }
        hideWorkItem = work
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0, execute: work)
    }

    func refreshForAccessibility() {
        guard showing else { return }
        LiquidGlassFactory.invalidateCache(for: pillGlass)
        LiquidGlassFactory.applyGlass(
            to: pillGlass,
            clear: false,
            interactive: false,
            tint: nil,
            dark: darkMode,
            cornerRadius: 20,
            reduceTransparency: UIAccessibility.isReduceTransparencyEnabled
        )
    }

    private func dismiss() {
        showing = false
        if UIAccessibility.isReduceMotionEnabled {
            pillGlass.alpha = 0
            pillGlass.isHidden = true
            return
        }
        UIView.animate(withDuration: 0.22, delay: 0, options: [.beginFromCurrentState, .curveEaseIn]) {
            self.pillGlass.alpha = 0
            self.pillGlass.transform = CGAffineTransform(translationX: 0, y: -10).scaledBy(x: 0.95, y: 0.95)
        } completion: { _ in
            if !self.showing {
                self.pillGlass.isHidden = true
                self.pillGlass.transform = .identity
            }
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let maxW = max(140, bounds.width - 48)
        let fit = label.sizeThatFits(CGSize(width: maxW - 32, height: 60))
        let w = min(maxW, max(96, ceil(fit.width) + 32))
        let h = max(40, ceil(fit.height) + 18)
        let topY = safeAreaInsets.top + 8
        let prev = pillGlass.transform
        pillGlass.transform = .identity
        pillGlass.frame = CGRect(x: (bounds.width - w) * 0.5, y: topY, width: w, height: h)
        label.frame = pillGlass.contentView.bounds.insetBy(dx: 16, dy: 6)
        LiquidGlassFactory.applyCornerRadius(to: pillGlass, radius: h * 0.5)
        pillGlass.transform = prev
    }
}
