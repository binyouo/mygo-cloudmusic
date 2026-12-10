import UIKit

/// Native iOS 26 Liquid Glass interactive controls rendered directly over the
/// Now Playing Metal living backdrop inside `sheetClipView`:
///   - Circular 36pt `.clear` UIGlassEffect Like (♥) and More (•••) orbs beside
///     the title, with native `UIButton.menu` (iOS 26 Liquid Glass UIMenu) bound
///     directly to `moreBtn` so tapping `•••` morphs the orb into Apple's real
///     context menu without hiding the overlay.
///   - Redesigned Apple Music iOS 26 portrait bottom bar (歌词 / 评论 / 待播):
///     compact, airy circular/capsule buttons inside a unified `UIGlassContainerEffect`
///     (never bulky full-width rectangular slabs):
///       * Resting state: clean translucent icon + crisp micro-badge (for comment
///         count) with subtle hover/press glass bloom.
///       * Active state (Lyrics / Queue open): bright translucent full-pill
///         highlight with crisp dark/white contrast just like Apple Music.
final class NowPlayingGlassOverlayView: PassthroughView {
    var onLike: (() -> Void)?
    var onMore: ((CGRect) -> Void)?
    var onMenuAction: ((String) -> Void)?
    var onToggleLyrics: (() -> Void)?
    var onOpenComments: (() -> Void)?
    var onOpenQueue: (() -> Void)?

    private var player = NowPlayingTransitionHost.PlayerModel()
    private var lastMenuSpec: NativeMenuSpec?
    private var overlayVisible = false

    // Upper Like + More clear glass container
    private let titleActionsContainer = UIVisualEffectView(effect: nil)
    private let titleActionsPass = PassthroughView()
    private let likeGlass = UIVisualEffectView(effect: nil)
    private let likeBtn = UIButton(type: .system)
    private let moreGlass = UIVisualEffectView(effect: nil)
    private let moreBtn = UIButton(type: .system)

    // Portrait bottom action bar: compact Apple Music style circular/pill buttons
    private let bottomContainer = UIVisualEffectView(effect: nil)
    private let bottomPass = PassthroughView()
    private let lyricsItem = NowPlayingActionOrb(symbol: "quote.bubble", accessibilityLabel: "歌词")
    private let commentsItem = NowPlayingActionOrb(symbol: "bubble.left", accessibilityLabel: "评论")
    private let queueItem = NowPlayingActionOrb(symbol: "list.bullet", accessibilityLabel: "待播清单")

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear

        titleActionsContainer.backgroundColor = .clear
        titleActionsContainer.overrideUserInterfaceStyle = .dark
        addSubview(titleActionsContainer)
        titleActionsContainer.contentView.addSubview(titleActionsPass)

        likeBtn.accessibilityLabel = "喜欢"
        likeBtn.addTarget(self, action: #selector(tapLike), for: .touchUpInside)
        likeGlass.contentView.addSubview(likeBtn)
        titleActionsPass.addSubview(likeGlass)

        let moreCfg = UIImage.SymbolConfiguration(pointSize: 15, weight: .semibold)
        moreBtn.setImage(UIImage(systemName: "ellipsis", withConfiguration: moreCfg), for: .normal)
        moreBtn.tintColor = UIColor.white.withAlphaComponent(0.94)
        moreBtn.accessibilityLabel = "更多"
        moreBtn.addTarget(self, action: #selector(tapMoreFallback), for: .touchUpInside)
        moreGlass.contentView.addSubview(moreBtn)
        titleActionsPass.addSubview(moreGlass)

        bottomContainer.backgroundColor = .clear
        bottomContainer.overrideUserInterfaceStyle = .dark
        addSubview(bottomContainer)
        bottomContainer.contentView.addSubview(bottomPass)

        lyricsItem.onTap = { [weak self] in
            ChromeHaptics.shared.selection()
            self?.onToggleLyrics?()
        }
        commentsItem.onTap = { [weak self] in
            ChromeHaptics.shared.light()
            self?.onOpenComments?()
        }
        queueItem.onTap = { [weak self] in
            ChromeHaptics.shared.light()
            self?.onOpenQueue?()
        }
        bottomPass.addSubview(lyricsItem)
        bottomPass.addSubview(commentsItem)
        bottomPass.addSubview(queueItem)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !isHidden, alpha > 0.01, isUserInteractionEnabled else { return nil }
        for target: UIView in [likeGlass, moreGlass, lyricsItem, commentsItem, queueItem] {
            guard !target.isHidden, target.alpha > 0.01 else { continue }
            let local = convert(point, to: target)
            // Expand hit area slightly for 36pt orbs to meet 44pt ergonomic target.
            let hitBounds = target.bounds.insetBy(dx: -4, dy: -4)
            if hitBounds.contains(local) {
                return target.hitTest(convert(point, to: target), with: event) ?? target
            }
        }
        return nil
    }

    func apply(_ next: NowPlayingTransitionHost.PlayerModel) {
        let old = player
        player = next

        let showOverlay = next.expanded && !next.modalOpen
        let visChanged = showOverlay != overlayVisible
        overlayVisible = showOverlay
        isUserInteractionEnabled = showOverlay

        if visChanged {
            if old.modalOpen != next.modalOpen && !next.reduceMotion {
                UIView.animate(withDuration: 0.16, delay: 0, options: [.beginFromCurrentState, .curveEaseOut]) {
                    self.titleActionsContainer.alpha = showOverlay ? 1 : 0
                    self.bottomContainer.alpha = showOverlay ? 1 : 0
                }
            } else {
                titleActionsContainer.alpha = showOverlay ? 1 : 0
                bottomContainer.alpha = showOverlay ? 1 : 0
            }
        }

        LiquidGlassFactory.applyContainer(to: titleActionsContainer, spacing: 8, reduceTransparency: next.reduceTransparency)
        LiquidGlassFactory.applyContainer(to: bottomContainer, spacing: 12, reduceTransparency: next.reduceTransparency)

        let accent = UIColor(hexString: next.accentHex, fallback: UIColor(red: 0.94, green: 0.28, blue: 0.30, alpha: 1))
        let reduceTrans = next.reduceTransparency
        let highContrast = next.highContrast

        // Like & More circular .clear Liquid Glass orbs
        let showLike = showOverlay && next.canLike && next.likeRect.width > 12
        let showMore = showOverlay && next.moreRect.width > 12
        likeGlass.isHidden = !showLike
        moreGlass.isHidden = !showMore

        if showLike {
            let heartCfg = UIImage.SymbolConfiguration(pointSize: 15.5, weight: .semibold)
            let heartName = next.liked ? "heart.fill" : "heart"
            likeBtn.setImage(UIImage(systemName: heartName, withConfiguration: heartCfg), for: .normal)
            likeBtn.tintColor = next.liked ? accent : UIColor.white.withAlphaComponent(0.94)
            likeBtn.accessibilityLabel = next.liked ? "取消喜欢" : "喜欢"
            likeBtn.accessibilityTraits = next.liked ? [.button, .selected] : .button

            let likeRad = min(next.likeRect.width, next.likeRect.height) * 0.5
            LiquidGlassFactory.applyGlass(
                to: likeGlass,
                clear: true,
                interactive: true,
                tint: nil,
                dark: true,
                cornerRadius: likeRad,
                reduceTransparency: reduceTrans,
                highContrast: highContrast
            )
        }

        if showMore {
            let moreRad = min(next.moreRect.width, next.moreRect.height) * 0.5
            LiquidGlassFactory.applyGlass(
                to: moreGlass,
                clear: true,
                interactive: true,
                tint: nil,
                dark: true,
                cornerRadius: moreRad,
                reduceTransparency: reduceTrans,
                highContrast: highContrast
            )
            // Attach native iOS 26 UIMenu directly to moreBtn when provided.
            if next.moreMenu != lastMenuSpec {
                lastMenuSpec = next.moreMenu
                if let spec = next.moreMenu {
                    moreBtn.menu = spec.makeUIMenu { [weak self] actionId in
                        ChromeHaptics.shared.light()
                        self?.onMenuAction?(actionId)
                    }
                    moreBtn.showsMenuAsPrimaryAction = true
                } else {
                    moreBtn.menu = nil
                    moreBtn.showsMenuAsPrimaryAction = false
                }
            }
        }

        // Portrait bottom action bar (歌词 / 评论 / 待播)
        let showBottom = showOverlay && !next.wide && next.actionsRect.width > 80 && next.actionsRect.height > 20
        lyricsItem.isHidden = !(showBottom && next.hasLyrics)
        commentsItem.isHidden = !(showBottom && next.hasComments)
        queueItem.isHidden = !showBottom

        if showBottom {
            if next.hasLyrics {
                let sym = next.isPodcast ? "captions.bubble" : "quote.bubble"
                let activeSym = next.isPodcast ? "captions.bubble.fill" : "quote.bubble.fill"
                let label = next.isPodcast ? "字幕" : "歌词"
                lyricsItem.configure(
                    symbol: next.lyricsOpen ? activeSym : sym,
                    badge: "",
                    active: next.lyricsOpen,
                    accessibilityLabel: next.lyricsOpen ? "返回封面" : label,
                    reduceMotion: next.reduceMotion,
                    reduceTransparency: reduceTrans,
                    highContrast: highContrast
                )
            }
            if next.hasComments {
                commentsItem.configure(
                    symbol: "bubble.left",
                    badge: next.commentCount,
                    active: false,
                    accessibilityLabel: next.commentCount.isEmpty ? "评论" : "评论 \(next.commentCount)",
                    reduceMotion: next.reduceMotion,
                    reduceTransparency: reduceTrans,
                    highContrast: highContrast
                )
            }
            queueItem.configure(
                symbol: "list.bullet",
                badge: "",
                active: next.queueOpen,
                accessibilityLabel: "待播清单",
                reduceMotion: next.reduceMotion,
                reduceTransparency: reduceTrans,
                highContrast: highContrast
            )
        }

        setNeedsLayout()
    }

    func refreshForAccessibility() {
        LiquidGlassFactory.invalidateCache(for: titleActionsContainer)
        LiquidGlassFactory.invalidateCache(for: bottomContainer)
        LiquidGlassFactory.invalidateCache(for: likeGlass)
        LiquidGlassFactory.invalidateCache(for: moreGlass)
        lyricsItem.invalidateGlass()
        commentsItem.invalidateGlass()
        queueItem.invalidateGlass()
        apply(player)
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        titleActionsContainer.frame = bounds
        titleActionsPass.frame = titleActionsContainer.contentView.bounds
        bottomContainer.frame = bounds
        bottomPass.frame = bottomContainer.contentView.bounds

        if !likeGlass.isHidden {
            likeGlass.frame = player.likeRect
            likeBtn.frame = likeGlass.contentView.bounds
        }
        if !moreGlass.isHidden {
            moreGlass.frame = player.moreRect
            moreBtn.frame = moreGlass.contentView.bounds
        }

        // Apple Music iOS 26 bottom action layout: evenly spaced compact 44pt
        // circular orbs (or pill for comment count), centered vertically in
        // actionsRect — never stretched into full-width gray slabs.
        let bar = player.actionsRect
        if bar.width > 80 && bar.height > 20 {
            var visible: [NowPlayingActionOrb] = []
            if !lyricsItem.isHidden { visible.append(lyricsItem) }
            if !commentsItem.isHidden { visible.append(commentsItem) }
            if !queueItem.isHidden { visible.append(queueItem) }
            let count = visible.count
            if count > 0 {
                let orbH: CGFloat = 44
                let y = bar.midY - orbH * 0.5
                if count == 1 {
                    let w = visible[0].preferredWidth(height: orbH)
                    visible[0].frame = CGRect(x: bar.midX - w * 0.5, y: y, width: w, height: orbH)
                } else {
                    // Distribute evenly across the bar's optical columns, matching
                    // Apple Music's 3-column icon rhythm (left / center / right).
                    let slotW = bar.width / CGFloat(count)
                    for (i, item) in visible.enumerated() {
                        let w = min(slotW - 8, item.preferredWidth(height: orbH))
                        let cx = bar.minX + slotW * (CGFloat(i) + 0.5)
                        item.frame = CGRect(x: cx - w * 0.5, y: y, width: w, height: orbH)
                    }
                }
            }
        }
    }

    @objc private func tapLike() {
        ChromeHaptics.shared.light()
        if !player.reduceMotion {
            UIView.animate(withDuration: 0.10, animations: {
                self.likeGlass.transform = CGAffineTransform(scaleX: 1.14, y: 1.14)
            }) { _ in
                UIView.animate(withDuration: 0.26, delay: 0, usingSpringWithDamping: 0.55, initialSpringVelocity: 0.6) {
                    self.likeGlass.transform = .identity
                }
            }
        }
        onLike?()
    }

    @objc private func tapMoreFallback() {
        guard !moreBtn.showsMenuAsPrimaryAction else { return }
        ChromeHaptics.shared.light()
        let anchor = moreGlass.convert(moreGlass.bounds, to: window)
        onMore?(anchor)
    }
}

/// Compact Apple Music iOS 26 Now Playing bottom action orb/pill:
///   - Resting: airy, frameless-looking icon (+ compact count label if present)
///     with gentle translucent glass pill on touch-down (Liquid Glass bloom).
///   - Active: crisp luminous translucent pill highlight with inverted dark
///     symbol (matching Apple Music's active Lyrics / Queue toggle).
private final class NowPlayingActionOrb: UIControl {
    var onTap: (() -> Void)?

    private let glassView = UIVisualEffectView(effect: nil)
    private let activePill = UIView()
    private let iconView = UIImageView()
    private let badgeLabel = UILabel()

    private var isActive = false
    private var badgeText = ""
    private var reduceMotion = false
    private var reduceTransparency = false
    private var highContrast = false

    init(symbol: String, accessibilityLabel: String) {
        super.init(frame: .zero)
        self.accessibilityTraits = .button
        self.accessibilityLabel = accessibilityLabel

        glassView.isUserInteractionEnabled = false
        glassView.alpha = 0
        addSubview(glassView)

        activePill.isUserInteractionEnabled = false
        activePill.layer.cornerCurve = .continuous
        activePill.alpha = 0
        addSubview(activePill)

        iconView.contentMode = .center
        iconView.isUserInteractionEnabled = false
        iconView.image = UIImage(systemName: symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: 19, weight: .semibold))
        addSubview(iconView)

        badgeLabel.font = .monospacedDigitSystemFont(ofSize: 12, weight: .semibold)
        badgeLabel.textAlignment = .left
        badgeLabel.isUserInteractionEnabled = false
        badgeLabel.isHidden = true
        addSubview(badgeLabel)

        addTarget(self, action: #selector(touchDown), for: [.touchDown, .touchDragEnter])
        addTarget(self, action: #selector(touchUp), for: [.touchUpOutside, .touchCancel, .touchDragExit])
        addTarget(self, action: #selector(tapped), for: .touchUpInside)
    }

    required init?(coder: NSCoder) { fatalError() }

    func preferredWidth(height: CGFloat) -> CGFloat {
        guard !badgeText.isEmpty else { return height }
        let sz = (badgeText as NSString).size(withAttributes: [.font: badgeLabel.font as Any])
        return max(height + 16, ceil(sz.width) + 52)
    }

    func invalidateGlass() {
        LiquidGlassFactory.invalidateCache(for: glassView)
    }

    func configure(
        symbol: String,
        badge: String,
        active: Bool,
        accessibilityLabel: String,
        reduceMotion: Bool,
        reduceTransparency: Bool,
        highContrast: Bool
    ) {
        self.reduceMotion = reduceMotion
        self.reduceTransparency = reduceTransparency
        self.highContrast = highContrast
        self.accessibilityLabel = accessibilityLabel
        self.accessibilityTraits = active ? [.button, .selected] : .button

        let cfg = UIImage.SymbolConfiguration(pointSize: 18.5, weight: .semibold)
        iconView.image = UIImage(systemName: symbol, withConfiguration: cfg)

        badgeText = badge
        badgeLabel.text = badge
        badgeLabel.isHidden = badge.isEmpty

        let fg: UIColor = active ? UIColor(red: 0.10, green: 0.10, blue: 0.13, alpha: 0.96) : UIColor.white.withAlphaComponent(0.78)
        iconView.tintColor = fg
        badgeLabel.textColor = active ? fg : UIColor.white.withAlphaComponent(0.68)

        activePill.backgroundColor = reduceTransparency
            ? UIColor.white.withAlphaComponent(0.92)
            : UIColor.white.withAlphaComponent(0.86)

        if active != isActive {
            isActive = active
            let changes = {
                self.activePill.alpha = active ? 1 : 0
                self.glassView.alpha = active ? 0 : (self.isHighlighted ? 1 : 0)
            }
            if reduceMotion {
                changes()
            } else {
                UIView.animate(withDuration: 0.22, delay: 0, usingSpringWithDamping: 0.82, initialSpringVelocity: 0.3, options: [.beginFromCurrentState], animations: changes)
            }
        } else {
            activePill.alpha = active ? 1 : 0
        }

        let r = bounds.height > 0 ? bounds.height * 0.5 : 22
        LiquidGlassFactory.applyGlass(
            to: glassView,
            clear: true,
            interactive: true,
            tint: UIColor.white.withAlphaComponent(0.10),
            dark: true,
            cornerRadius: r,
            reduceTransparency: reduceTransparency,
            highContrast: highContrast
        )
        setNeedsLayout()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let h = bounds.height
        let r = h * 0.5
        glassView.frame = bounds
        LiquidGlassFactory.applyCornerRadius(to: glassView, radius: r)

        activePill.frame = bounds.insetBy(dx: 3, dy: 3)
        activePill.layer.cornerRadius = (h - 6) * 0.5

        if badgeLabel.isHidden {
            iconView.frame = bounds
        } else {
            let badgeW = ceil((badgeText as NSString).size(withAttributes: [.font: badgeLabel.font as Any]).width)
            let iconW: CGFloat = 22
            let gap: CGFloat = 5
            let total = iconW + gap + badgeW
            let startX = (bounds.width - total) * 0.5
            iconView.frame = CGRect(x: startX, y: 0, width: iconW, height: h)
            badgeLabel.frame = CGRect(x: startX + iconW + gap, y: 0, width: badgeW + 2, height: h)
        }
    }

    @objc private func touchDown() {
        let changes = {
            if !self.isActive {
                self.glassView.alpha = 1
            }
            if !self.reduceMotion {
                self.transform = CGAffineTransform(scaleX: 1.08, y: 1.08)
            }
        }
        if reduceMotion {
            changes()
        } else {
            UIView.animate(withDuration: 0.14, delay: 0, options: [.beginFromCurrentState, .curveEaseOut], animations: changes)
        }
    }

    @objc private func touchUp() {
        let changes = {
            if !self.isActive {
                self.glassView.alpha = 0
            }
            self.transform = .identity
        }
        if reduceMotion {
            changes()
        } else {
            UIView.animate(withDuration: 0.26, delay: 0, usingSpringWithDamping: 0.70, initialSpringVelocity: 0.3, options: [.beginFromCurrentState], animations: changes)
        }
    }

    @objc private func tapped() {
        touchUp()
        onTap?()
    }
}
