import UIKit
import QuartzCore

/// Native iOS 26 UIGlassEffect + UIGlassContainerEffect overlay for dynamic
/// in-flow interactive glass surfaces across detail pages, user profiles, and
/// library grids (detail hero action bar, "歌手主页" pill, cover grid "•••" orbs).
///
/// Key invariants:
///   - Exact `hitTest(_:with:)` only matching visible glass frames; all other
///     touches pass straight through to the underlying Metal SurfaceWindow.
///   - `ScrollAwareTapView` forwards drags to `scrollTarget` so vertical page
///     scrolling never stalls when a finger lands on a glass pill or bar.
///   - Clipped cleanly below the fixed top navigation bar with smooth fade-out.
final class PhoneGlassSurfacesOverlayView: PassthroughView {
    struct Action: Equatable {
        var id: String
        var symbol: String
        var label: String
        var disabled: Bool
    }

    struct Item: Equatable {
        var id: String
        var kind: String // "bar", "pill", "orb"
        var rect: CGRect
        var radius: CGFloat
        var onDark: Bool
        var symbol: String
        var label: String
        var disabled: Bool
        var actions: [Action]
    }

    struct State: Equatable {
        var visible = false
        var clipRight: CGFloat = 0
        var dark = false
        var accentHex = "#e03131"
        var reduceMotion = false
        var reduceTransparency = false
        var highContrast = false
        var items: [Item] = []
    }

    var onAction: ((String, CGRect) -> Void)?
    weak var scrollTarget: UIView?

    private let isPreview: Bool
    private var state = State()
    private let clipView = PassthroughView()
    private let glassContainer = UIVisualEffectView(effect: nil)
    private var itemViews: [String: SurfaceGlassItemView] = [:]
    private var orderedIds: [String] = []

    init(frame: CGRect = .zero, isPreview: Bool = false) {
        self.isPreview = isPreview
        super.init(frame: frame)
        backgroundColor = .clear

        clipView.backgroundColor = .clear
        clipView.clipsToBounds = true
        addSubview(clipView)

        glassContainer.backgroundColor = .clear
        clipView.addSubview(glassContainer)
        isHidden = true
        if isPreview {
            isUserInteractionEnabled = false
        }
    }

    required init?(coder: NSCoder) { fatalError() }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !isHidden, alpha > 0.01, isUserInteractionEnabled else { return nil }
        guard !clipView.isHidden, clipView.frame.contains(point) else { return nil }
        for id in orderedIds.reversed() {
            guard let v = itemViews[id], !v.isHidden, v.alpha > 0.05 else { continue }
            let local = convert(point, to: v)
            let pad: CGFloat = v.kind == "orb" ? -4 : -2
            if v.bounds.insetBy(dx: pad, dy: pad).contains(local) {
                return v.hitTest(local, with: event) ?? v
            }
        }
        return nil
    }

    func refreshForAccessibility() {
        LiquidGlassFactory.invalidateCache(for: glassContainer)
        for v in itemViews.values {
            v.invalidateGlass()
        }
        let cur = state
        state = State()
        apply(cur)
    }

    func apply(_ next: State) {
        state = next
        let show = next.visible && !next.items.isEmpty
        isHidden = !show
        isUserInteractionEnabled = show && !isPreview && next.clipRight <= 0
        if !show {
            for v in itemViews.values { v.isHidden = true }
            return
        }

        LiquidGlassFactory.applyContainer(to: glassContainer, spacing: 8, reduceTransparency: next.reduceTransparency)

        var seen = Set<String>()
        orderedIds.removeAll(keepingCapacity: true)
        for item in next.items {
            seen.insert(item.id)
            orderedIds.append(item.id)
            let v: SurfaceGlassItemView
            if let existing = itemViews[item.id] {
                v = existing
            } else {
                v = SurfaceGlassItemView()
                v.onTrigger = { [weak self] actionId, sourceView in
                    guard let self else { return }
                    let anchor = sourceView.convert(sourceView.bounds, to: self.window)
                    self.onAction?(actionId, anchor)
                }
                glassContainer.contentView.addSubview(v)
                itemViews[item.id] = v
            }
            v.scrollTarget = scrollTarget
            v.configure(
                item: item,
                dark: next.dark,
                reduceMotion: next.reduceMotion,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
        }

        // Remove stale item views not present in this frame.
        for (id, v) in itemViews where !seen.contains(id) {
            v.removeFromSuperview()
            itemViews.removeValue(forKey: id)
        }

        CATransaction.begin()
        CATransaction.setDisableActions(true)
        layoutSurfaceFrames()
        CATransaction.commit()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        layoutSurfaceFrames()
        CATransaction.commit()
    }

    private func layoutSurfaceFrames() {
        guard !isHidden else { return }
        let safe = window?.safeAreaInsets ?? safeAreaInsets
        let top = safe.top
        let barH: CGFloat = (bounds.width > bounds.height && bounds.height < 500 && top <= 0) ? 48 : 44
        let clipTop = top + barH
        let clipW = state.clipRight > 0 ? min(bounds.width, state.clipRight) : bounds.width
        let clipH = max(0, bounds.height - clipTop)
        clipView.frame = CGRect(x: 0, y: clipTop, width: clipW, height: clipH)
        glassContainer.frame = CGRect(x: 0, y: 0, width: bounds.width, height: clipH)

        for item in state.items {
            guard let v = itemViews[item.id] else { continue }
            let r = item.rect
            let localY = r.minY - clipTop
            let frame = CGRect(x: r.minX, y: localY, width: r.width, height: r.height)
            let onScreen = r.width > 4 && r.height > 4 && frame.maxY > -4 && frame.minY < clipView.bounds.height + 4
            v.isHidden = !onScreen
            guard onScreen else { continue }

            let fade: CGFloat
            if localY < 0 {
                fade = max(0, min(1, (localY + 26) / 26))
            } else {
                fade = 1
            }
            v.alpha = fade
            v.frame = frame
            v.layoutContent()
        }
    }
}

private final class SurfaceGlassItemView: UIVisualEffectView {
    var kind = "pill"
    var onTrigger: ((String, UIView) -> Void)?
    weak var scrollTarget: UIView? {
        didSet {
            singleTap.scrollTarget = scrollTarget
            for seg in segTaps { seg.scrollTarget = scrollTarget }
        }
    }

    private var item = PhoneGlassSurfacesOverlayView.Item(
        id: "", kind: "pill", rect: .zero, radius: 16, onDark: true,
        symbol: "", label: "", disabled: false, actions: []
    )
    private var reduceMotion = false

    // Single orb or pill controls
    private let singleTap = ScrollAwareTapView()
    private let singleIcon = UIImageView()
    private let singleLabel = UILabel()

    // Multi-segment action bar controls
    private var segTaps: [ScrollAwareTapView] = []
    private var segIcons: [UIImageView] = []
    private var segLabels: [UILabel] = []
    private var segDividers: [UIView] = []

    init() {
        super.init(effect: nil)
        singleTap.onTap = { [weak self] in
            guard let self, !self.item.disabled else { return }
            ChromeHaptics.shared.light()
            self.onTrigger?(self.item.id, self)
        }
        singleTap.onPressChanged = { [weak self] pressed in
            guard let self, !self.item.disabled else { return }
            self.animatePress(pressed: pressed, scale: self.kind == "orb" ? 0.90 : 0.96)
        }
        singleTap.isAccessibilityElement = true
        singleTap.accessibilityTraits = .button
        contentView.addSubview(singleTap)

        singleIcon.contentMode = .center
        singleIcon.isUserInteractionEnabled = false
        singleTap.addSubview(singleIcon)

        singleLabel.font = .systemFont(ofSize: 12.5, weight: .semibold)
        singleLabel.lineBreakMode = .byClipping
        singleLabel.isUserInteractionEnabled = false
        singleTap.addSubview(singleLabel)
    }

    required init?(coder: NSCoder) { fatalError() }

    func invalidateGlass() {
        LiquidGlassFactory.invalidateCache(for: self)
    }

    func configure(
        item: PhoneGlassSurfacesOverlayView.Item,
        dark: Bool,
        reduceMotion: Bool,
        reduceTransparency: Bool,
        highContrast: Bool
    ) {
        self.item = item
        self.kind = item.kind
        self.reduceMotion = reduceMotion

        let useDark = dark || item.onDark
        overrideUserInterfaceStyle = useDark ? .dark : .light
        let rad = item.radius > 0 ? item.radius : min(item.rect.width, item.rect.height) * 0.5
        LiquidGlassFactory.applyGlass(
            to: self,
            clear: false,
            interactive: true,
            tint: nil,
            dark: useDark,
            cornerRadius: rad,
            reduceTransparency: reduceTransparency,
            highContrast: highContrast
        )

        let fg: UIColor = useDark ? UIColor.white.withAlphaComponent(0.95) : .label
        let isBar = item.kind == "bar" && !item.actions.isEmpty
        singleTap.isHidden = isBar

        if !isBar {
            clearBarSegments()
            singleTap.accessibilityLabel = item.label
            singleTap.alpha = item.disabled ? 0.45 : 1
            if !item.symbol.isEmpty {
                let pt: CGFloat = item.kind == "orb" ? 14.5 : 13
                let cfg = UIImage.SymbolConfiguration(pointSize: pt, weight: .semibold)
                singleIcon.image = UIImage(systemName: item.symbol, withConfiguration: cfg)
                singleIcon.tintColor = fg
                singleIcon.isHidden = false
            } else {
                singleIcon.isHidden = true
            }
            if item.kind == "orb" || item.label.isEmpty {
                singleLabel.isHidden = true
            } else {
                singleLabel.text = item.label
                singleLabel.textColor = fg
                singleLabel.isHidden = false
            }
        } else {
            rebuildBarSegmentsIfNeeded(count: item.actions.count)
            let divCol: UIColor = useDark
                ? UIColor.white.withAlphaComponent(0.18)
                : UIColor(red: 0.24, green: 0.24, blue: 0.26, alpha: 0.16)
            for div in segDividers { div.backgroundColor = divCol }

            let cfg = UIImage.SymbolConfiguration(pointSize: 13.5, weight: .semibold)
            for (i, act) in item.actions.enumerated() {
                let tap = segTaps[i]
                tap.scrollTarget = scrollTarget
                tap.accessibilityLabel = act.label
                tap.alpha = act.disabled ? 0.45 : 1
                tap.onTap = { [weak self, weak tap] in
                    guard let self, !act.disabled else { return }
                    ChromeHaptics.shared.light()
                    self.onTrigger?(act.id, tap ?? self)
                }
                tap.onPressChanged = { [weak self, weak tap] pressed in
                    guard let self, !act.disabled, let tap else { return }
                    if self.reduceMotion {
                        tap.alpha = pressed ? 0.65 : 1
                    } else {
                        UIView.animate(withDuration: 0.12, delay: 0, options: [.beginFromCurrentState, .allowUserInteraction]) {
                            tap.alpha = pressed ? 0.65 : 1
                        }
                    }
                }
                let icon = segIcons[i]
                if !act.symbol.isEmpty {
                    icon.image = UIImage(systemName: act.symbol, withConfiguration: cfg)
                    icon.tintColor = fg
                    icon.isHidden = false
                } else {
                    icon.isHidden = true
                }
                let lbl = segLabels[i]
                lbl.text = act.label
                lbl.textColor = fg
            }
        }
    }

    func layoutContent() {
        let b = contentView.bounds
        guard b.width > 2, b.height > 2 else { return }
        if !singleTap.isHidden {
            singleTap.frame = b
            if singleLabel.isHidden {
                singleIcon.frame = b
            } else if singleIcon.isHidden {
                singleLabel.textAlignment = .center
                singleLabel.frame = b.insetBy(dx: 8, dy: 0)
            } else {
                singleLabel.textAlignment = .left
                let iconW: CGFloat = 15
                let gap: CGFloat = 5
                let tw = ceil(((singleLabel.text ?? "") as NSString).size(withAttributes: [.font: singleLabel.font as Any]).width)
                let total = iconW + gap + tw
                let x = max(8, (b.width - total) * 0.5)
                singleIcon.frame = CGRect(x: x, y: (b.height - iconW) * 0.5, width: iconW, height: iconW)
                singleLabel.frame = CGRect(x: x + iconW + gap, y: 0, width: min(tw + 2, b.width - x - iconW - gap - 4), height: b.height)
            }
            return
        }

        let n = segTaps.count
        guard n > 0 else { return }
        let slotW = b.width / CGFloat(n)
        for i in 0..<n {
            let x = CGFloat(i) * slotW
            segTaps[i].frame = CGRect(x: x, y: 0, width: slotW, height: b.height)
            let icon = segIcons[i]
            let lbl = segLabels[i]
            let tw = ceil(((lbl.text ?? "") as NSString).size(withAttributes: [.font: lbl.font as Any]).width)
            if icon.isHidden {
                lbl.textAlignment = .center
                lbl.frame = CGRect(x: 4, y: 0, width: max(0, slotW - 8), height: b.height)
            } else {
                lbl.textAlignment = .left
                let iconW: CGFloat = 15
                let gap: CGFloat = 5
                let total = min(slotW - 10, iconW + gap + tw)
                let sx = max(5, (slotW - total) * 0.5)
                icon.frame = CGRect(x: sx, y: (b.height - iconW) * 0.5, width: iconW, height: iconW)
                lbl.frame = CGRect(x: sx + iconW + gap, y: 0, width: max(0, slotW - sx - iconW - gap - 4), height: b.height)
            }
        }
        for (i, div) in segDividers.enumerated() {
            let dx = CGFloat(i + 1) * slotW
            div.frame = CGRect(x: dx - 0.5, y: 10, width: 1, height: max(0, b.height - 20))
        }
    }

    private func clearBarSegments() {
        guard !segTaps.isEmpty else { return }
        for v in segTaps { v.removeFromSuperview() }
        for v in segDividers { v.removeFromSuperview() }
        segTaps.removeAll()
        segIcons.removeAll()
        segLabels.removeAll()
        segDividers.removeAll()
    }

    private func rebuildBarSegmentsIfNeeded(count: Int) {
        guard segTaps.count != count else { return }
        clearBarSegments()
        for i in 0..<count {
            let tap = ScrollAwareTapView()
            tap.isAccessibilityElement = true
            tap.accessibilityTraits = .button
            contentView.addSubview(tap)
            segTaps.append(tap)

            let icon = UIImageView()
            icon.contentMode = .center
            icon.isUserInteractionEnabled = false
            tap.addSubview(icon)
            segIcons.append(icon)

            let lbl = UILabel()
            lbl.font = .monospacedDigitSystemFont(ofSize: 13, weight: .semibold)
            lbl.lineBreakMode = .byTruncatingTail
            lbl.isUserInteractionEnabled = false
            tap.addSubview(lbl)
            segLabels.append(lbl)

            if i > 0 {
                let div = UIView()
                div.isUserInteractionEnabled = false
                contentView.addSubview(div)
                segDividers.append(div)
            }
        }
    }

    private func animatePress(pressed: Bool, scale: CGFloat) {
        if reduceMotion {
            transform = pressed ? CGAffineTransform(scaleX: scale, y: scale) : .identity
            return
        }
        UIView.animate(
            withDuration: pressed ? 0.11 : 0.24,
            delay: 0,
            usingSpringWithDamping: pressed ? 1.0 : 0.72,
            initialSpringVelocity: 0,
            options: [.allowUserInteraction, .beginFromCurrentState]
        ) {
            self.transform = pressed ? CGAffineTransform(scaleX: scale, y: scale) : .identity
        }
    }
}

/// Touch receiver that keeps native iOS 26 UIGlassEffect interactive touch
/// handling while simultaneously forwarding drags to the underlying MyGo
/// SurfaceWindow so starting a vertical scroll gesture on a glass surface
/// never stalls the list.
final class ScrollAwareTapView: UIView {
    weak var scrollTarget: UIView?
    var onTap: (() -> Void)?
    var onPressChanged: ((Bool) -> Void)?

    private var startPoint: CGPoint = .zero
    private var movedTooFar = false
    private var tracking = false

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        if let t = touches.first {
            startPoint = t.location(in: window)
            movedTooFar = false
            tracking = true
            onPressChanged?(true)
        }
        scrollTarget?.touchesBegan(touches, with: event)
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) {
        if tracking, let t = touches.first {
            let cur = t.location(in: window)
            let dist = hypot(cur.x - startPoint.x, cur.y - startPoint.y)
            if dist > 10 && !movedTooFar {
                movedTooFar = true
                onPressChanged?(false)
            }
        }
        scrollTarget?.touchesMoved(touches, with: event)
    }

    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) {
        let shouldFire = tracking && !movedTooFar
        tracking = false
        onPressChanged?(false)
        if shouldFire {
            scrollTarget?.touchesCancelled(touches, with: event)
            onTap?()
        } else {
            scrollTarget?.touchesEnded(touches, with: event)
        }
    }

    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) {
        tracking = false
        movedTooFar = false
        onPressChanged?(false)
        scrollTarget?.touchesCancelled(touches, with: event)
    }
}
