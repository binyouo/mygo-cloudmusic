import UIKit
import QuartzCore

/// Native iOS 26 UIGlassEffect + UIGlassContainerEffect overlay for the 我的
/// page's two hero interactive sections:
///   1. Liked Songs card ("我喜欢的音乐") paired with its interactive Heart-Mode
///      pill ("心动模式" / "退出心动模式"), clipping and fading cleanly beneath
///      the top navigation bar as the page scrolls.
///   2. Playlist toolbar row ([ 创建歌单 | 收藏歌单 ] segmented glass capsule +
///      Grid/List orb + New Playlist "+" orb) inside a unified
///      `UIGlassContainerEffect`, tracking in-flow scroll and pinning cleanly
///      below the top navigation bar so scrolled playlists refract beneath it.
final class PhoneGlassLibraryOverlayView: PassthroughView, UIGestureRecognizerDelegate {
    struct State: Equatable {
        var visible = false
        var likedVisible = false
        var likedId: Int64 = 0
        var likedCount = 0
        var heartActive = false
        var heartStarting = false
        var heartLabel = "心动模式"
        var likedRect: CGRect = .zero
        var tabsVisible = false
        var tabsSelected = 0
        var createdCount = 0
        var savedCount = 0
        var gridMode = false
        var tabsRect: CGRect = .zero
        var dark = false
        var accentHex = "#e03131"
        var reduceMotion = false
        var reduceTransparency = false
        var highContrast = false
    }

    var onOpenLiked: (() -> Void)?
    var onHeartMode: (() -> Void)?
    var onSelectTab: ((Int) -> Void)?
    var onToggleGrid: (() -> Void)?
    var onNewPlaylist: (() -> Void)?

    weak var scrollTarget: UIView?

    private var state = State()

    // Clipped scroll viewport for the Liked Songs card so it glides cleanly
    // beneath the fixed top navigation bar.
    private let likedClipView = PassthroughView()
    private let likedContainer = UIVisualEffectView(effect: nil)
    private let likedCardGlass = UIVisualEffectView(effect: nil)
    private let likedTouch = ScrollAwareTapView()
    private let heartBadge = UIView()
    private let heartBadgeGradient = CAGradientLayer()
    private let heartBadgeIcon = UIImageView()
    private let likedTitleLabel = UILabel()
    private let likedCountLabel = UILabel()

    private let heartPillGlass = UIVisualEffectView(effect: nil)
    private let heartPillTouch = ScrollAwareTapView()
    private let heartPillIcon = UIImageView()
    private let heartPillLabel = UILabel()

    // Unified UIGlassContainerEffect for the 创建歌单/收藏歌单 + Grid/List + "+" row.
    private let tabsContainer = UIVisualEffectView(effect: nil)
    private let tabsSegmentGlass = UIVisualEffectView(effect: nil)
    private let segmentSelectionPill = UIView()
    private let segmentDivider = UIView()
    private var segmentButtons: [UIButton] = []
    private var segmentDragSlot: CGFloat?
    private var segmentDragLastIdx = -1
    private var segmentPan: UIPanGestureRecognizer!

    private let layoutOrbGlass = UIVisualEffectView(effect: nil)
    private let layoutOrbBtn = UIButton(type: .system)
    private let newPlaylistOrbGlass = UIVisualEffectView(effect: nil)
    private let newPlaylistOrbBtn = UIButton(type: .system)

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear

        likedClipView.backgroundColor = .clear
        likedClipView.clipsToBounds = true
        addSubview(likedClipView)

        likedContainer.backgroundColor = .clear
        likedClipView.addSubview(likedContainer)

        setupLikedCard()
        setupTabsBar()
        isHidden = true
    }

    required init?(coder: NSCoder) { fatalError() }

    private func setupLikedCard() {
        likedTouch.onTap = { [weak self] in
            ChromeHaptics.shared.light()
            self?.onOpenLiked?()
        }
        likedTouch.onPressChanged = { [weak self] pressed in
            self?.animatePress(self?.likedCardGlass, pressed: pressed, scale: 0.982)
        }
        likedTouch.accessibilityLabel = "我喜欢的音乐"
        likedTouch.accessibilityTraits = .button
        likedTouch.isAccessibilityElement = true
        likedCardGlass.contentView.addSubview(likedTouch)

        heartBadge.isUserInteractionEnabled = false
        heartBadge.layer.cornerCurve = .continuous
        heartBadge.layer.cornerRadius = 12
        heartBadge.clipsToBounds = true
        heartBadgeGradient.startPoint = CGPoint(x: 0.15, y: 0.05)
        heartBadgeGradient.endPoint = CGPoint(x: 0.85, y: 0.95)
        heartBadge.layer.addSublayer(heartBadgeGradient)
        likedTouch.addSubview(heartBadge)

        let heartCfg = UIImage.SymbolConfiguration(pointSize: 20, weight: .semibold)
        heartBadgeIcon.image = UIImage(systemName: "heart.fill", withConfiguration: heartCfg)
        heartBadgeIcon.tintColor = .white
        heartBadgeIcon.contentMode = .center
        heartBadge.addSubview(heartBadgeIcon)

        likedTitleLabel.text = "我喜欢的音乐"
        likedTitleLabel.font = .systemFont(ofSize: 16, weight: .semibold)
        likedTitleLabel.lineBreakMode = .byTruncatingTail
        likedTitleLabel.isUserInteractionEnabled = false
        likedTouch.addSubview(likedTitleLabel)

        likedCountLabel.font = .monospacedDigitSystemFont(ofSize: 13, weight: .regular)
        likedCountLabel.lineBreakMode = .byTruncatingTail
        likedCountLabel.isUserInteractionEnabled = false
        likedTouch.addSubview(likedCountLabel)

        likedContainer.contentView.addSubview(likedCardGlass)

        // Independent interactive UIGlassEffect Heart-Mode pill inside the same container.
        heartPillTouch.onTap = { [weak self] in
            ChromeHaptics.shared.light()
            self?.onHeartMode?()
        }
        heartPillTouch.onPressChanged = { [weak self] pressed in
            self?.animatePress(self?.heartPillGlass, pressed: pressed, scale: 0.94)
        }
        heartPillTouch.isAccessibilityElement = true
        heartPillTouch.accessibilityTraits = .button
        heartPillGlass.contentView.addSubview(heartPillTouch)

        heartPillIcon.contentMode = .center
        heartPillIcon.isUserInteractionEnabled = false
        heartPillTouch.addSubview(heartPillIcon)

        heartPillLabel.font = .systemFont(ofSize: 12.5, weight: .semibold)
        heartPillLabel.lineBreakMode = .byClipping
        heartPillLabel.isUserInteractionEnabled = false
        heartPillTouch.addSubview(heartPillLabel)

        likedContainer.contentView.addSubview(heartPillGlass)
    }

    private func setupTabsBar() {
        tabsContainer.backgroundColor = .clear
        addSubview(tabsContainer)

        segmentDivider.isUserInteractionEnabled = false
        tabsSegmentGlass.contentView.addSubview(segmentDivider)

        segmentSelectionPill.isUserInteractionEnabled = false
        segmentSelectionPill.layer.cornerCurve = .continuous
        tabsSegmentGlass.contentView.addSubview(segmentSelectionPill)

        for i in 0..<2 {
            let btn = UIButton(type: .custom)
            btn.tag = i
            btn.titleLabel?.lineBreakMode = .byClipping
            btn.titleLabel?.numberOfLines = 1
            btn.addTarget(self, action: #selector(tapSegment(_:)), for: .touchUpInside)
            tabsSegmentGlass.contentView.addSubview(btn)
            segmentButtons.append(btn)
        }

        segmentPan = UIPanGestureRecognizer(target: self, action: #selector(handleSegmentPan(_:)))
        segmentPan.cancelsTouchesInView = true
        segmentPan.delegate = self
        tabsSegmentGlass.contentView.addGestureRecognizer(segmentPan)
        tabsContainer.contentView.addSubview(tabsSegmentGlass)

        layoutOrbBtn.addTarget(self, action: #selector(tapToggleGrid), for: .touchUpInside)
        layoutOrbGlass.contentView.addSubview(layoutOrbBtn)
        tabsContainer.contentView.addSubview(layoutOrbGlass)

        let plusCfg = UIImage.SymbolConfiguration(pointSize: 16.5, weight: .semibold)
        newPlaylistOrbBtn.setImage(UIImage(systemName: "plus", withConfiguration: plusCfg), for: .normal)
        newPlaylistOrbBtn.accessibilityLabel = "新建歌单"
        newPlaylistOrbBtn.addTarget(self, action: #selector(tapNewPlaylist), for: .touchUpInside)
        newPlaylistOrbGlass.contentView.addSubview(newPlaylistOrbBtn)
        tabsContainer.contentView.addSubview(newPlaylistOrbGlass)
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !isHidden, alpha > 0.01, isUserInteractionEnabled else { return nil }
        if !tabsContainer.isHidden, tabsContainer.alpha > 0.01 {
            for glass in [tabsSegmentGlass, layoutOrbGlass, newPlaylistOrbGlass] {
                guard !glass.isHidden, glass.alpha > 0.01 else { continue }
                let local = convert(point, to: glass)
                if glass.bounds.insetBy(dx: -3, dy: -3).contains(local) {
                    return glass.hitTest(local, with: event) ?? glass
                }
            }
        }
        if !likedClipView.isHidden, !likedContainer.isHidden, likedClipView.frame.contains(point) {
            for glass in [heartPillGlass, likedCardGlass] {
                guard !glass.isHidden, glass.alpha > 0.01 else { continue }
                let local = convert(point, to: glass)
                if glass.bounds.contains(local) {
                    return glass.hitTest(local, with: event) ?? glass
                }
            }
        }
        return nil
    }

    override func gestureRecognizerShouldBegin(_ gr: UIGestureRecognizer) -> Bool {
        guard gr === segmentPan, let pan = gr as? UIPanGestureRecognizer else {
            return super.gestureRecognizerShouldBegin(gr)
        }
        let vel = pan.velocity(in: tabsSegmentGlass.contentView)
        // Only hijack horizontal drags; vertical drags stay free for page scrolling.
        return abs(vel.x) > abs(vel.y) * 1.15 && abs(vel.x) > 8
    }

    func refreshForAccessibility() {
        LiquidGlassFactory.invalidateCache(for: likedContainer)
        LiquidGlassFactory.invalidateCache(for: likedCardGlass)
        LiquidGlassFactory.invalidateCache(for: heartPillGlass)
        LiquidGlassFactory.invalidateCache(for: tabsContainer)
        LiquidGlassFactory.invalidateCache(for: tabsSegmentGlass)
        LiquidGlassFactory.invalidateCache(for: layoutOrbGlass)
        LiquidGlassFactory.invalidateCache(for: newPlaylistOrbGlass)
        let current = state
        state = State()
        apply(current)
    }

    func apply(_ next: State) {
        let old = state
        state = next

        likedTouch.scrollTarget = scrollTarget
        heartPillTouch.scrollTarget = scrollTarget

        let showAny = next.visible && (next.likedVisible || next.tabsVisible)
        isHidden = !showAny
        isUserInteractionEnabled = showAny
        if !showAny { return }

        let style: UIUserInterfaceStyle = next.dark ? .dark : .light
        likedContainer.overrideUserInterfaceStyle = style
        tabsContainer.overrideUserInterfaceStyle = style

        let accent = UIColor(hexString: next.accentHex, fallback: UIColor(red: 0.88, green: 0.19, blue: 0.19, alpha: 1))
        let fg: UIColor = next.dark ? .white : .label
        let muted: UIColor = next.dark ? UIColor.white.withAlphaComponent(0.64) : .secondaryLabel

        // 1. Liked Songs card + Heart-Mode native glass
        let showLiked = next.likedVisible && next.likedRect.width > 40 && next.likedRect.height > 20
        likedClipView.isHidden = !showLiked
        if showLiked {
            LiquidGlassFactory.applyContainer(to: likedContainer, spacing: 8, reduceTransparency: next.reduceTransparency)
            LiquidGlassFactory.applyGlass(
                to: likedCardGlass,
                clear: false,
                interactive: true,
                tint: nil,
                dark: next.dark,
                cornerRadius: 16,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )

            let deepAccent = mixColor(accent, with: .black, ratio: 0.35)
            heartBadgeGradient.colors = [accent.cgColor, deepAccent.cgColor]
            likedTitleLabel.textColor = fg
            likedCountLabel.textColor = muted
            likedCountLabel.text = "\(next.likedCount) 首"

            let pillTint: UIColor = next.heartActive
                ? accent.withAlphaComponent(next.dark ? 0.34 : 0.20)
                : accent.withAlphaComponent(next.dark ? 0.18 : 0.10)
            LiquidGlassFactory.applyGlass(
                to: heartPillGlass,
                clear: false,
                interactive: true,
                tint: pillTint,
                dark: next.dark,
                cornerRadius: 18,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )

            let pillSymbol = next.heartActive ? "xmark" : "heart.fill"
            let symCfg = UIImage.SymbolConfiguration(pointSize: next.heartActive ? 11.5 : 12.5, weight: .semibold)
            heartPillIcon.image = UIImage(systemName: pillSymbol, withConfiguration: symCfg)
            heartPillIcon.tintColor = accent
            heartPillLabel.text = next.heartLabel.isEmpty ? "心动模式" : next.heartLabel
            heartPillLabel.textColor = accent
            heartPillTouch.accessibilityLabel = heartPillLabel.text
        }

        // 2. 创建歌单 / 收藏歌单 + Grid/List + "+" native UIGlassContainerEffect row
        let showTabs = next.tabsVisible && next.tabsRect.width > 120 && next.tabsRect.height > 20
        tabsContainer.isHidden = !showTabs
        if showTabs {
            LiquidGlassFactory.applyContainer(to: tabsContainer, spacing: 8, reduceTransparency: next.reduceTransparency)
            LiquidGlassFactory.applyGlass(
                to: tabsSegmentGlass,
                clear: false,
                interactive: true,
                tint: nil,
                dark: next.dark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
            LiquidGlassFactory.applyGlass(
                to: layoutOrbGlass,
                clear: false,
                interactive: true,
                tint: nil,
                dark: next.dark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
            LiquidGlassFactory.applyGlass(
                to: newPlaylistOrbGlass,
                clear: false,
                interactive: true,
                tint: nil,
                dark: next.dark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )

            let createdTitle = next.createdCount > 0 ? "创建歌单 (\(next.createdCount))" : "创建歌单"
            let savedTitle = next.savedCount > 0 ? "收藏歌单 (\(next.savedCount))" : "收藏歌单"
            if segmentButtons.count == 2 {
                segmentButtons[0].setTitle(createdTitle, for: .normal)
                segmentButtons[0].accessibilityLabel = "创建歌单"
                segmentButtons[1].setTitle(savedTitle, for: .normal)
                segmentButtons[1].accessibilityLabel = "收藏歌单"
            }

            let gridSymbol = next.gridMode ? "list.bullet" : "square.grid.2x2"
            let gridCfg = UIImage.SymbolConfiguration(pointSize: 15.5, weight: .medium)
            layoutOrbBtn.setImage(UIImage(systemName: gridSymbol, withConfiguration: gridCfg), for: .normal)
            layoutOrbBtn.tintColor = fg
            layoutOrbBtn.accessibilityLabel = next.gridMode ? "切换为列表视图" : "切换为封面网格"
            newPlaylistOrbBtn.tintColor = fg

            let segChanged = old.tabsSelected != next.tabsSelected
            updateSegmentAppearance(lifted: segmentDragSlot != nil)
            if segChanged && segmentDragSlot == nil && !next.reduceMotion && old.tabsVisible {
                let timing = UISpringTimingParameters(duration: 0.32, bounce: 0.16)
                let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
                anim.addAnimations { self.layoutSegmentPill() }
                anim.startAnimation()
            }
        }

        CATransaction.begin()
        CATransaction.setDisableActions(true)
        layoutOverlayFrames()
        CATransaction.commit()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        CATransaction.begin()
        CATransaction.setDisableActions(true)
        layoutOverlayFrames()
        CATransaction.commit()
    }

    private func layoutOverlayFrames() {
        guard !isHidden else { return }

        let top = safeAreaInsets.top
        let barH: CGFloat = (bounds.width > bounds.height && bounds.height < 500 && top <= 0) ? 48 : 44
        let navBottom = top + barH

        // 1. Liked card layout inside top-clipped viewport
        if !likedClipView.isHidden {
            let clipTop = navBottom
            likedClipView.frame = CGRect(x: 0, y: clipTop, width: bounds.width, height: max(0, bounds.height - clipTop))
            likedContainer.frame = likedClipView.bounds

            let r = state.likedRect
            let localY = r.minY - clipTop
            let cardFrame = CGRect(x: r.minX, y: localY, width: r.width, height: r.height)
            let onScreen = cardFrame.maxY > -4 && cardFrame.minY < likedClipView.bounds.height + 4
            likedContainer.isHidden = !onScreen

            if onScreen {
                // Smoothly fade out as the card slides under the navigation bar.
                let fade: CGFloat
                if localY < 0 {
                    fade = max(0, min(1, (localY + 34) / 34))
                } else {
                    fade = 1
                }
                likedCardGlass.alpha = fade
                heartPillGlass.alpha = fade

                likedCardGlass.frame = cardFrame
                likedTouch.frame = likedCardGlass.contentView.bounds

                let padX: CGFloat = 14
                let badgeSize: CGFloat = 48
                heartBadge.frame = CGRect(x: padX, y: (cardFrame.height - badgeSize) * 0.5, width: badgeSize, height: badgeSize)
                heartBadgeGradient.frame = heartBadge.bounds
                heartBadgeIcon.frame = heartBadge.bounds

                // Heart-Mode glass pill anchored on the right inside the card.
                let pillH: CGFloat = 36
                let pillPadX: CGFloat = 12
                let iconW: CGFloat = 15
                let iconGap: CGFloat = 5
                let textW = ceil(((heartPillLabel.text ?? "") as NSString).size(withAttributes: [.font: heartPillLabel.font as Any]).width)
                let pillW = min(cardFrame.width * 0.48, max(82, pillPadX * 2 + iconW + iconGap + textW))
                let pillFrame = CGRect(
                    x: cardFrame.maxX - 12 - pillW,
                    y: cardFrame.midY - pillH * 0.5,
                    width: pillW,
                    height: pillH
                )
                heartPillGlass.frame = pillFrame
                heartPillTouch.frame = heartPillGlass.contentView.bounds
                heartPillIcon.frame = CGRect(x: pillPadX, y: (pillH - iconW) * 0.5, width: iconW, height: iconW)
                heartPillLabel.frame = CGRect(x: pillPadX + iconW + iconGap, y: 0, width: max(0, pillW - pillPadX * 2 - iconW - iconGap), height: pillH)

                let textX = padX + badgeSize + 12
                let textMaxX = pillFrame.minX - cardFrame.minX - 10
                let textWAvail = max(40, textMaxX - textX)
                let midY = cardFrame.height * 0.5
                likedTitleLabel.frame = CGRect(x: textX, y: midY - 19, width: textWAvail, height: 21)
                likedCountLabel.frame = CGRect(x: textX, y: midY + 3, width: textWAvail, height: 17)
            }
        }

        // 2. 创建歌单/收藏歌单 + Grid/List + "+" toolbar row (pins cleanly below nav bar)
        if !tabsContainer.isHidden {
            tabsContainer.frame = bounds

            let r = state.tabsRect
            let pinnedY = navBottom + 8
            let y = max(r.minY, pinnedY)
            let h: CGFloat = 40
            let orb: CGFloat = 40
            let gap: CGFloat = 8
            let segW = max(120, r.width - orb * 2 - gap * 2)

            let segFrame = CGRect(x: r.minX, y: y, width: segW, height: h)
            let layoutFrame = CGRect(x: segFrame.maxX + gap, y: y, width: orb, height: orb)
            let plusFrame = CGRect(x: layoutFrame.maxX + gap, y: y, width: orb, height: orb)

            tabsSegmentGlass.frame = segFrame
            layoutOrbGlass.frame = layoutFrame
            layoutOrbBtn.frame = layoutOrbGlass.contentView.bounds
            newPlaylistOrbGlass.frame = plusFrame
            newPlaylistOrbBtn.frame = newPlaylistOrbGlass.contentView.bounds

            layoutSegmentContent()
        }
    }

    private func updateSegmentAppearance(lifted: Bool) {
        segmentDivider.backgroundColor = state.dark
            ? UIColor.white.withAlphaComponent(0.14)
            : UIColor(red: 0.24, green: 0.24, blue: 0.26, alpha: 0.14)

        if state.dark {
            segmentSelectionPill.backgroundColor = UIColor.white.withAlphaComponent(lifted ? 0.24 : 0.16)
            segmentSelectionPill.layer.borderWidth = lifted ? 0.75 : 0
            segmentSelectionPill.layer.borderColor = UIColor.white.withAlphaComponent(0.28).cgColor
            segmentSelectionPill.layer.shadowOpacity = 0
        } else {
            segmentSelectionPill.backgroundColor = lifted
                ? UIColor.white.withAlphaComponent(0.88)
                : UIColor.white.withAlphaComponent(0.78)
            segmentSelectionPill.layer.borderWidth = 0.5
            segmentSelectionPill.layer.borderColor = UIColor.white.withAlphaComponent(0.75).cgColor
            segmentSelectionPill.layer.shadowColor = UIColor.black.cgColor
            segmentSelectionPill.layer.shadowOpacity = 0.10
            segmentSelectionPill.layer.shadowRadius = 4
            segmentSelectionPill.layer.shadowOffset = CGSize(width: 0, height: 1.5)
        }

        let sel = max(0, min(1, state.tabsSelected))
        let activeColor: UIColor = state.dark ? .white : .label
        let mutedColor: UIColor = state.dark ? UIColor.white.withAlphaComponent(0.64) : .secondaryLabel
        for (i, btn) in segmentButtons.enumerated() {
            let on = (i == sel)
            btn.setTitleColor(on ? activeColor : mutedColor, for: .normal)
            btn.titleLabel?.font = .monospacedDigitSystemFont(ofSize: 13, weight: on ? .semibold : .medium)
            btn.accessibilityTraits = on ? [.button, .selected] : .button
        }
    }

    private func layoutSegmentContent() {
        let b = tabsSegmentGlass.contentView.bounds
        guard b.width > 12, b.height > 8, segmentButtons.count == 2 else { return }
        let inset: CGFloat = 3
        let innerW = b.width - 2 * inset
        let innerH = b.height - 2 * inset
        let slotW = innerW * 0.5
        for (i, btn) in segmentButtons.enumerated() {
            btn.frame = CGRect(x: inset + CGFloat(i) * slotW, y: inset, width: slotW, height: innerH)
        }
        layoutSegmentPill()
    }

    private func layoutSegmentPill() {
        let b = tabsSegmentGlass.contentView.bounds
        guard b.width > 12, b.height > 8 else { return }
        let inset: CGFloat = 3
        let innerW = b.width - 2 * inset
        let innerH = b.height - 2 * inset
        let slotW = innerW * 0.5
        let slot: CGFloat
        if let drag = segmentDragSlot {
            slot = max(0, min(1, drag))
        } else {
            slot = CGFloat(max(0, min(1, state.tabsSelected)))
        }
        let lift: CGFloat = segmentDragSlot != nil ? 1.0 : 0.0
        let growX = lift * 1.5
        let growY = lift * 1.0
        let pillFrame = CGRect(
            x: inset + slot * slotW - growX,
            y: inset - growY,
            width: slotW + 2 * growX,
            height: innerH + 2 * growY
        )
        segmentSelectionPill.frame = pillFrame
        segmentSelectionPill.layer.cornerRadius = pillFrame.height * 0.5

        let divX = inset + slotW
        segmentDivider.frame = CGRect(x: divX - 0.4, y: 10, width: 0.8, height: b.height - 20)
        segmentDivider.alpha = (divX >= pillFrame.minX - 4 && divX <= pillFrame.maxX + 4) ? 0 : 1
    }

    @objc private func tapSegment(_ sender: UIButton) {
        let idx = sender.tag
        guard idx != state.tabsSelected else { return }
        ChromeHaptics.shared.selection()
        state.tabsSelected = idx
        updateSegmentAppearance(lifted: false)
        if !state.reduceMotion {
            let timing = UISpringTimingParameters(duration: 0.32, bounce: 0.16)
            let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
            anim.addAnimations { self.layoutSegmentPill() }
            anim.startAnimation()
        } else {
            layoutSegmentPill()
        }
        onSelectTab?(idx)
    }

    @objc private func handleSegmentPan(_ gr: UIPanGestureRecognizer) {
        let b = tabsSegmentGlass.contentView.bounds
        let inset: CGFloat = 3
        let innerW = max(1, b.width - 2 * inset)
        let slotW = innerW * 0.5
        let x = gr.location(in: tabsSegmentGlass.contentView).x
        let rawSlot = max(0, min(1, (x - inset) / slotW - 0.5))

        switch gr.state {
        case .began:
            segmentDragSlot = rawSlot
            segmentDragLastIdx = Int(round(rawSlot))
            updateSegmentAppearance(lifted: true)
            layoutSegmentPill()
        case .changed:
            segmentDragSlot = rawSlot
            let nearest = Int(round(rawSlot))
            if nearest != segmentDragLastIdx {
                segmentDragLastIdx = nearest
                ChromeHaptics.shared.selection()
            }
            layoutSegmentPill()
        case .ended, .cancelled, .failed:
            let finalIdx = max(0, min(1, Int(round(rawSlot))))
            segmentDragSlot = nil
            updateSegmentAppearance(lifted: false)
            if finalIdx != state.tabsSelected {
                state.tabsSelected = finalIdx
                updateSegmentAppearance(lifted: false)
                onSelectTab?(finalIdx)
            }
            if !state.reduceMotion {
                let timing = UISpringTimingParameters(duration: 0.30, bounce: 0.16)
                let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
                anim.addAnimations { self.layoutSegmentPill() }
                anim.startAnimation()
            } else {
                layoutSegmentPill()
            }
        default:
            break
        }
    }

    @objc private func tapToggleGrid() {
        ChromeHaptics.shared.selection()
        onToggleGrid?()
    }

    @objc private func tapNewPlaylist() {
        ChromeHaptics.shared.light()
        onNewPlaylist?()
    }

    private func animatePress(_ view: UIView?, pressed: Bool, scale: CGFloat) {
        guard let view else { return }
        if state.reduceMotion {
            view.transform = pressed ? CGAffineTransform(scaleX: scale, y: scale) : .identity
            return
        }
        UIView.animate(
            withDuration: pressed ? 0.12 : 0.24,
            delay: 0,
            usingSpringWithDamping: pressed ? 1.0 : 0.72,
            initialSpringVelocity: 0,
            options: [.allowUserInteraction, .beginFromCurrentState]
        ) {
            view.transform = pressed ? CGAffineTransform(scaleX: scale, y: scale) : .identity
        }
    }

    private func mixColor(_ a: UIColor, with b: UIColor, ratio: CGFloat) -> UIColor {
        var ar: CGFloat = 0, ag: CGFloat = 0, ab: CGFloat = 0, aa: CGFloat = 1
        var br: CGFloat = 0, bg: CGFloat = 0, bb: CGFloat = 0, ba: CGFloat = 1
        a.getRed(&ar, green: &ag, blue: &ab, alpha: &aa)
        b.getRed(&br, green: &bg, blue: &bb, alpha: &ba)
        let t = max(0, min(1, ratio))
        return UIColor(
            red: ar + (br - ar) * t,
            green: ag + (bg - ag) * t,
            blue: ab + (bb - ab) * t,
            alpha: aa + (ba - aa) * t
        )
    }
}

/// Touch receiver that keeps native iOS 26 UIGlassEffect interactive touch
/// handling while simultaneously forwarding drags to the underlying MyGo
/// SurfaceWindow so starting a vertical scroll gesture on a glass card never
/// stalls the list.
private final class ScrollAwareTapView: UIView {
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
