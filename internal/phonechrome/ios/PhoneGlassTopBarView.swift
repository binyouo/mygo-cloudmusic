import UIKit

/// Native iOS 26 UIGlassContainerEffect top navigation bar hosting all fixed
/// glass capsules: Back capsule ([ < 上页标题 ]), Playlist unified toolbar
/// ([ 🔍 | ••• ]), single Search orb, standalone More orb (for albums/podcasts/
/// unsaved playlists), Read-All pill, Inbox bell with attached badge, Settings
/// orb, and Sort cancel/done pills.
///
/// Key improvements:
///   - Idempotent UIGlassEffect caching (never breaks interactive touch bloom).
///   - Direct `UIButton.menu` binding on `•••` buttons for genuine iOS 26 Liquid
///     Glass orb-to-menu morphing.
///   - Ergonomic 40–44pt hit targets and accurate inline header alignment.
///   - Smooth swipe-back tracking and animated dark/light transitions.
final class PhoneGlassTopBarView: PassthroughView {
    struct State: Equatable {
        var visible = false
        var onDark = false
        var sorting = false
        var sortSending = false
        var backTitle = ""
        var leftKind = "" // "", "drawer"
        var title = ""
        var rightKind = "" // "", "playlist_search", "playlist_manage", "page_more", "read_all", "settings", "peer_profile"
        var rightDisabled = false
        var rightLabel = ""
        var swipeProgress: CGFloat = 0
        var offsetX: CGFloat = 0
        var clipRight: CGFloat = 0
        var rightMenu: NativeMenuSpec?
        var segmentItems: [String] = []
        var segmentBadges: [Int] = []
        var segmentSelected = 0
        var dark = false
        var accentHex = "#e03131"
        var reduceMotion = false
        var reduceTransparency = false
        var highContrast = false
    }

    var onBack: (() -> Void)?
    var onDrawerMenu: (() -> Void)?
    var onPlaylistSearch: (() -> Void)?
    var onPlaylistMore: ((CGRect) -> Void)?
    var onMenuAction: ((String) -> Void)?
    var onReadAll: (() -> Void)?
    var onSettings: (() -> Void)?
    var onPeerProfile: (() -> Void)?
    var onSegmentSelected: ((Int) -> Void)?
    var onSortCancel: (() -> Void)?
    var onSortDone: (() -> Void)?

    private let isPreview: Bool
    private var state = State()
    private var lastRightMenu: NativeMenuSpec?
    private let clipView = PassthroughView()
    private let glassContainer = UIVisualEffectView(effect: nil)
    private let rowPassthrough = PassthroughView()

    // Left controls
    private let collapsedBarBackdrop = UIVisualEffectView(effect: nil)
    private let collapsedBarMask = CAGradientLayer()
    private let collapsedTitleLabel = UILabel()
    private var collapsedTitleAlpha: CGFloat = 0
    private let backGlass = UIVisualEffectView(effect: nil)
    private let backButton = UIButton(type: .system)
    private let drawerGlass = UIVisualEffectView(effect: nil)
    private let drawerButton = UIButton(type: .system)
    private let sortCancelGlass = UIVisualEffectView(effect: nil)
    private let sortCancelButton = UIButton(type: .system)

    // Right controls
    private let rightGlass = UIVisualEffectView(effect: nil)
    private let playlistSearchBtn = UIButton(type: .system)
    private let playlistDivider = UIView()
    private let playlistMoreBtn = UIButton(type: .system)
    private let pageMoreBtn = UIButton(type: .system)
    private let readAllBtn = UIButton(type: .system)
    private let settingsBtn = UIButton(type: .system)
    private let peerProfileBtn = UIButton(type: .system)
    private let sortDoneGlass = UIVisualEffectView(effect: nil)
    private let sortDoneButton = UIButton(type: .system)

    // Pinned native iOS 26 Liquid Glass segmented bar (e.g. Messages: 私信 / 评论 / @我 / 通知)
    private let segmentGlass = UIVisualEffectView(effect: nil)
    private let segmentSelectionPill = UIView()
    private var segmentDividers: [UIView] = []
    private var segmentButtons: [UIButton] = []
    private var segmentDots: [UIView] = []
    private var segmentDragSlot: CGFloat?
    private var segmentDragLastIdx = -1
    private var segmentBuiltItems: [String] = []

    init(frame: CGRect = .zero, isPreview: Bool = false) {
        self.isPreview = isPreview
        super.init(frame: frame)
        clipView.backgroundColor = .clear
        clipView.clipsToBounds = true
        addSubview(clipView)

        collapsedBarBackdrop.isUserInteractionEnabled = false
        collapsedBarBackdrop.alpha = 0
        collapsedBarBackdrop.isHidden = true
        collapsedBarMask.startPoint = CGPoint(x: 0.5, y: 0)
        collapsedBarMask.endPoint = CGPoint(x: 0.5, y: 1)
        collapsedBarMask.colors = [
            UIColor.black.withAlphaComponent(1.0).cgColor,
            UIColor.black.withAlphaComponent(0.75).cgColor,
            UIColor.black.withAlphaComponent(0.0).cgColor,
        ]
        collapsedBarMask.locations = [0.0, 0.58, 1.0]
        collapsedBarBackdrop.layer.mask = collapsedBarMask
        clipView.addSubview(collapsedBarBackdrop)

        collapsedTitleLabel.font = .systemFont(ofSize: 16.5, weight: .semibold)
        collapsedTitleLabel.textAlignment = .center
        collapsedTitleLabel.isUserInteractionEnabled = false
        collapsedTitleLabel.alpha = 0
        collapsedTitleLabel.isHidden = true
        clipView.addSubview(collapsedTitleLabel)

        glassContainer.backgroundColor = .clear
        clipView.addSubview(glassContainer)
        glassContainer.contentView.addSubview(rowPassthrough)

        setupBackCapsule()
        setupDrawerOrb()
        setupSortControls()
        setupRightToolbar()
        setupSegmentBar()
        if isPreview {
            isHidden = true
            isUserInteractionEnabled = false
        }
    }

    required init?(coder: NSCoder) { fatalError() }

    private func setupBackCapsule() {
        var cfg = UIButton.Configuration.plain()
        cfg.contentInsets = NSDirectionalEdgeInsets(top: 0, leading: 10, bottom: 0, trailing: 14)
        cfg.imagePadding = 4
        cfg.image = UIImage(systemName: "chevron.left", withConfiguration: UIImage.SymbolConfiguration(pointSize: 15.5, weight: .semibold))
        cfg.titleLineBreakMode = .byTruncatingTail
        backButton.configuration = cfg
        backButton.accessibilityLabel = "返回"
        backButton.addTarget(self, action: #selector(tapBack), for: .touchUpInside)
        backGlass.contentView.addSubview(backButton)
        rowPassthrough.addSubview(backGlass)
    }

    private func setupDrawerOrb() {
        drawerButton.setImage(
            UIImage(systemName: "line.3.horizontal", withConfiguration: UIImage.SymbolConfiguration(pointSize: 16, weight: .semibold)),
            for: .normal
        )
        drawerButton.accessibilityLabel = "打开设置侧边栏"
        drawerButton.addTarget(self, action: #selector(tapDrawerMenu), for: .touchUpInside)
        drawerGlass.isHidden = true
        drawerGlass.contentView.addSubview(drawerButton)
        rowPassthrough.addSubview(drawerGlass)
    }

    func setCollapsedTitleAlpha(_ alpha: CGFloat) {
        let clamped = max(0, min(1, alpha))
        collapsedTitleAlpha = clamped
        guard !state.title.isEmpty, state.visible else {
            collapsedBarBackdrop.isHidden = true
            collapsedBarBackdrop.alpha = 0
            collapsedTitleLabel.isHidden = true
            collapsedTitleLabel.alpha = 0
            return
        }
        let hidden = clamped <= 0.01
        collapsedBarBackdrop.isHidden = hidden
        collapsedBarBackdrop.alpha = clamped
        collapsedTitleLabel.isHidden = hidden
        collapsedTitleLabel.alpha = clamped
    }

    private func setupSortControls() {
        sortCancelButton.titleLabel?.font = .systemFont(ofSize: 15, weight: .medium)
        sortCancelButton.setTitle("取消", for: .normal)
        sortCancelButton.accessibilityLabel = "取消排序"
        sortCancelButton.addTarget(self, action: #selector(tapSortCancel), for: .touchUpInside)
        sortCancelGlass.contentView.addSubview(sortCancelButton)
        rowPassthrough.addSubview(sortCancelGlass)

        sortDoneButton.titleLabel?.font = .systemFont(ofSize: 15, weight: .semibold)
        sortDoneButton.setTitle("完成", for: .normal)
        sortDoneButton.accessibilityLabel = "完成排序"
        sortDoneButton.addTarget(self, action: #selector(tapSortDone), for: .touchUpInside)
        sortDoneGlass.contentView.addSubview(sortDoneButton)
        rowPassthrough.addSubview(sortDoneGlass)
    }

    private func setupRightToolbar() {
        let iconCfg = UIImage.SymbolConfiguration(pointSize: 16, weight: .semibold)
        playlistSearchBtn.setImage(UIImage(systemName: "magnifyingglass", withConfiguration: iconCfg), for: .normal)
        playlistSearchBtn.accessibilityLabel = "在歌单内搜索"
        playlistSearchBtn.addTarget(self, action: #selector(tapPlaylistSearch), for: .touchUpInside)

        playlistMoreBtn.setImage(UIImage(systemName: "ellipsis", withConfiguration: iconCfg), for: .normal)
        playlistMoreBtn.accessibilityLabel = "歌单操作"
        playlistMoreBtn.addTarget(self, action: #selector(tapPlaylistMoreFallback), for: .touchUpInside)

        pageMoreBtn.setImage(UIImage(systemName: "ellipsis", withConfiguration: iconCfg), for: .normal)
        pageMoreBtn.accessibilityLabel = "更多操作"
        pageMoreBtn.addTarget(self, action: #selector(tapPlaylistMoreFallback), for: .touchUpInside)

        var rcfg = UIButton.Configuration.plain()
        rcfg.contentInsets = NSDirectionalEdgeInsets(top: 0, leading: 12, bottom: 0, trailing: 13)
        rcfg.imagePadding = 5
        rcfg.titleLineBreakMode = .byClipping
        rcfg.image = UIImage(systemName: "checkmark", withConfiguration: UIImage.SymbolConfiguration(pointSize: 12.5, weight: .bold))
        readAllBtn.configuration = rcfg
        readAllBtn.titleLabel?.numberOfLines = 1
        readAllBtn.accessibilityLabel = "全部已读"
        readAllBtn.addTarget(self, action: #selector(tapReadAll), for: .touchUpInside)

        let rootIconCfg = UIImage.SymbolConfiguration(pointSize: 17, weight: .semibold)
        settingsBtn.setImage(UIImage(systemName: "gearshape", withConfiguration: rootIconCfg), for: .normal)
        settingsBtn.accessibilityLabel = "设置"
        settingsBtn.addTarget(self, action: #selector(tapSettings), for: .touchUpInside)

        peerProfileBtn.setImage(UIImage(systemName: "person.crop.circle", withConfiguration: rootIconCfg), for: .normal)
        peerProfileBtn.accessibilityLabel = "查看对方主页"
        peerProfileBtn.addTarget(self, action: #selector(tapPeerProfile), for: .touchUpInside)

        rightGlass.contentView.addSubview(playlistSearchBtn)
        rightGlass.contentView.addSubview(playlistDivider)
        rightGlass.contentView.addSubview(playlistMoreBtn)
        rightGlass.contentView.addSubview(pageMoreBtn)
        rightGlass.contentView.addSubview(readAllBtn)
        rightGlass.contentView.addSubview(settingsBtn)
        rightGlass.contentView.addSubview(peerProfileBtn)
        rowPassthrough.addSubview(rightGlass)
    }

    private func setupSegmentBar() {
        segmentGlass.isHidden = true
        segmentSelectionPill.isUserInteractionEnabled = false
        segmentSelectionPill.layer.cornerCurve = .continuous
        segmentGlass.contentView.addSubview(segmentSelectionPill)

        let pan = UIPanGestureRecognizer(target: self, action: #selector(handleSegmentPan(_:)))
        pan.cancelsTouchesInView = false
        segmentGlass.addGestureRecognizer(pan)

        rowPassthrough.addSubview(segmentGlass)
    }

    func containsInteractiveSegment(at pointInSelf: CGPoint) -> Bool {
        guard !isHidden, !segmentGlass.isHidden, alpha > 0.01 else { return false }
        let local = convert(pointInSelf, to: segmentGlass)
        return segmentGlass.bounds.insetBy(dx: -4, dy: -4).contains(local)
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !isHidden, alpha > 0.01, isUserInteractionEnabled else { return nil }
        for glass in [backGlass, drawerGlass, sortCancelGlass, rightGlass, sortDoneGlass, segmentGlass] {
            guard !glass.isHidden, glass.alpha > 0.01 else { continue }
            let local = convert(point, to: glass)
            if glass.bounds.insetBy(dx: -3, dy: -3).contains(local) {
                return glass.hitTest(local, with: event) ?? glass
            }
        }
        return nil
    }

    func apply(_ next: State, immediate: Bool = false) {
        let old = state
        let visibilityChanged = next.visible != old.visible
        state = next

        LiquidGlassFactory.applyContainer(to: glassContainer, spacing: 10, reduceTransparency: next.reduceTransparency)
        glassContainer.overrideUserInterfaceStyle = next.dark ? .dark : .light
        backGlass.overrideUserInterfaceStyle = (next.dark || (next.onDark && !next.sorting)) ? .dark : .light
        rightGlass.overrideUserInterfaceStyle = (next.dark || (next.onDark && !next.sorting && next.rightKind != "read_all")) ? .dark : .light

        let accent = UIColor(hexString: next.accentHex)
        let onDark = next.onDark && !next.sorting
        let fg: UIColor = onDark ? .white : (next.dark ? .white : .label)

        // Back capsule
        let showBack = !next.sorting && !next.backTitle.isEmpty
        backGlass.isHidden = !showBack
        if showBack {
            var cfg = backButton.configuration ?? .plain()
            let title = next.backTitle == "__icon__" ? "" : next.backTitle
            cfg.attributedTitle = title.isEmpty ? nil : AttributedString(
                title,
                attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 15, weight: .semibold)])
            )
            cfg.baseForegroundColor = fg
            cfg.contentInsets = title.isEmpty
                ? .zero
                : NSDirectionalEdgeInsets(top: 0, leading: 10, bottom: 0, trailing: 14)
            backButton.configuration = cfg
            backButton.accessibilityLabel = title.isEmpty ? "返回" : "返回 \(title)"
            LiquidGlassFactory.applyGlass(
                to: backGlass,
                clear: onDark,
                interactive: true,
                tint: nil,
                dark: next.dark || onDark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
        }

        // Left drawer menu orb (e.g. root tabs without back stack)
        let showDrawer = !next.sorting && next.backTitle.isEmpty && next.leftKind == "drawer"
        drawerGlass.isHidden = !showDrawer
        if showDrawer {
            drawerGlass.overrideUserInterfaceStyle = (next.dark || onDark) ? .dark : .light
            drawerButton.tintColor = fg
            LiquidGlassFactory.applyGlass(
                to: drawerGlass,
                clear: onDark,
                interactive: true,
                tint: nil,
                dark: next.dark || onDark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
        }

        // Collapsed top-bar soft progressive scroll-edge blur + title (matching 推荐/播客)
        let hasTitle = next.visible && !next.title.isEmpty
        if hasTitle {
            collapsedTitleLabel.text = next.title
            collapsedTitleLabel.textColor = next.dark ? .white : .label
            let style: UIBlurEffect.Style = next.dark ? .systemThinMaterialDark : .systemThinMaterialLight
            collapsedBarBackdrop.effect = next.reduceTransparency ? nil : UIBlurEffect(style: style)
            collapsedBarBackdrop.backgroundColor = next.reduceTransparency
                ? (next.dark ? UIColor(red: 0.102, green: 0.102, blue: 0.125, alpha: 0.92) : UIColor.white.withAlphaComponent(0.92))
                : .clear
            let hidden = collapsedTitleAlpha <= 0.01
            collapsedBarBackdrop.isHidden = hidden
            collapsedBarBackdrop.alpha = collapsedTitleAlpha
            collapsedTitleLabel.isHidden = hidden
            collapsedTitleLabel.alpha = collapsedTitleAlpha
        } else {
            collapsedBarBackdrop.isHidden = true
            collapsedBarBackdrop.alpha = 0
            collapsedTitleLabel.isHidden = true
            collapsedTitleLabel.alpha = 0
        }

        // Sorting pills
        sortCancelGlass.isHidden = !next.sorting
        sortDoneGlass.isHidden = !next.sorting
        if next.sorting {
            sortCancelButton.setTitleColor(accent, for: .normal)
            sortCancelButton.isEnabled = !next.sortSending
            sortCancelGlass.alpha = next.sortSending ? 0.45 : 1.0

            sortDoneButton.setTitle(next.sortSending ? "保存中…" : "完成", for: .normal)
            sortDoneButton.setTitleColor(accent, for: .normal)
            sortDoneButton.isEnabled = !next.sortSending
            sortDoneGlass.alpha = next.sortSending ? 0.45 : 1.0

            LiquidGlassFactory.applyGlass(
                to: sortCancelGlass,
                clear: false,
                interactive: true,
                dark: next.dark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
            LiquidGlassFactory.applyGlass(
                to: sortDoneGlass,
                clear: false,
                interactive: true,
                dark: next.dark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
        }

        // Right toolbar
        let showRight = !next.sorting && !next.rightKind.isEmpty
        rightGlass.isHidden = !showRight
        if showRight {
            playlistSearchBtn.isHidden = !(next.rightKind == "playlist_search" || next.rightKind == "playlist_manage")
            playlistDivider.isHidden = next.rightKind != "playlist_manage"
            playlistMoreBtn.isHidden = next.rightKind != "playlist_manage"
            pageMoreBtn.isHidden = next.rightKind != "page_more"
            readAllBtn.isHidden = next.rightKind != "read_all"
            settingsBtn.isHidden = next.rightKind != "settings"
            peerProfileBtn.isHidden = next.rightKind != "peer_profile"

            playlistSearchBtn.tintColor = fg
            playlistMoreBtn.tintColor = fg
            pageMoreBtn.tintColor = fg
            playlistDivider.backgroundColor = fg.withAlphaComponent(0.20)
            settingsBtn.tintColor = next.dark ? .white : .label
            peerProfileBtn.tintColor = next.dark ? .white : .label

            // Attach native iOS 26 UIMenu directly to the ••• trigger button.
            if next.rightMenu != lastRightMenu {
                lastRightMenu = next.rightMenu
                let menu = next.rightMenu?.makeUIMenu { [weak self] actionId in
                    ChromeHaptics.shared.light()
                    self?.onMenuAction?(actionId)
                }
                playlistMoreBtn.menu = menu
                playlistMoreBtn.showsMenuAsPrimaryAction = menu != nil
                pageMoreBtn.menu = menu
                pageMoreBtn.showsMenuAsPrimaryAction = menu != nil
            }

            if next.rightKind == "read_all" {
                let text = next.rightLabel.isEmpty ? "全部已读" : next.rightLabel
                var rcfg = readAllBtn.configuration ?? .plain()
                rcfg.titleLineBreakMode = .byClipping
                rcfg.attributedTitle = AttributedString(
                    text,
                    attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 13.5, weight: .semibold)])
                )
                rcfg.baseForegroundColor = next.dark ? .white : .label
                rcfg.imageColorTransformer = UIConfigurationColorTransformer { _ in accent }
                readAllBtn.configuration = rcfg
                readAllBtn.titleLabel?.numberOfLines = 1
                readAllBtn.accessibilityLabel = text
                readAllBtn.isEnabled = !next.rightDisabled
                rightGlass.alpha = next.rightDisabled ? 0.48 : 1.0
                LiquidGlassFactory.applyGlass(
                    to: rightGlass,
                    clear: false,
                    interactive: true,
                    dark: next.dark,
                    cornerRadius: 20,
                    reduceTransparency: next.reduceTransparency,
                    highContrast: next.highContrast
                )
            } else if next.rightKind == "settings" || next.rightKind == "peer_profile" {
                rightGlass.alpha = 1.0
                LiquidGlassFactory.applyGlass(
                    to: rightGlass,
                    clear: false,
                    interactive: true,
                    dark: next.dark,
                    cornerRadius: 20,
                    reduceTransparency: next.reduceTransparency,
                    highContrast: next.highContrast
                )
            } else {
                rightGlass.alpha = 1.0
                LiquidGlassFactory.applyGlass(
                    to: rightGlass,
                    clear: onDark,
                    interactive: true,
                    dark: next.dark || onDark,
                    cornerRadius: 20,
                    reduceTransparency: next.reduceTransparency,
                    highContrast: next.highContrast
                )
            }
        }

        // Pinned native Liquid Glass segmented bar (Messages categories)
        let showSeg = !next.sorting && !next.segmentItems.isEmpty
        let segWasHidden = segmentGlass.isHidden
        segmentGlass.isHidden = !showSeg
        if showSeg {
            segmentGlass.overrideUserInterfaceStyle = next.dark ? .dark : .light
            rebuildSegmentButtonsIfNeeded(items: next.segmentItems)
            LiquidGlassFactory.applyGlass(
                to: segmentGlass,
                clear: false,
                interactive: true,
                dark: next.dark,
                cornerRadius: 20,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )
            updateSegmentAppearance(lifted: segmentDragSlot != nil)
        } else {
            segmentDragSlot = nil
        }

        // Track interactive swipe-back smoothly so chrome glides out with the pushed page.
        let swipeAlpha = max(0, 1 - next.swipeProgress * 1.4)

        let segSelChanged = showSeg && !segWasHidden && old.segmentSelected != next.segmentSelected && old.segmentItems == next.segmentItems
        if segSelChanged && !next.reduceMotion && segmentDragSlot == nil && !isPreview {
            let timing = UISpringTimingParameters(duration: 0.32, bounce: 0.16)
            let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
            anim.addAnimations {
                self.layoutSegmentPill()
            }
            anim.startAnimation()
        } else {
            UIView.performWithoutAnimation {
                CATransaction.begin()
                CATransaction.setDisableActions(true)
                layoutControls()
                CATransaction.commit()
            }
        }

        if isPreview {
            isUserInteractionEnabled = false
            alpha = next.visible ? 1.0 : 0.0
            isHidden = !next.visible
            return
        }

        if visibilityChanged {
            let targetAlpha: CGFloat = next.visible ? swipeAlpha : 0.0
            isUserInteractionEnabled = next.visible
            if next.reduceMotion || immediate {
                alpha = targetAlpha
                isHidden = !next.visible
            } else {
                if next.visible { isHidden = false }
                UIView.animate(withDuration: 0.18, delay: 0, options: [.beginFromCurrentState, .curveEaseOut]) {
                    self.alpha = targetAlpha
                } completion: { _ in
                    if !self.state.visible { self.isHidden = true }
                }
            }
        } else if next.visible {
            // Only update alpha for swipe-back without clobbering an active visibility fade.
            if next.swipeProgress != old.swipeProgress || immediate {
                alpha = swipeAlpha
            }
        }
    }

    func refreshForAccessibility() {
        LiquidGlassFactory.invalidateCache(for: glassContainer)
        LiquidGlassFactory.invalidateCache(for: backGlass)
        LiquidGlassFactory.invalidateCache(for: drawerGlass)
        LiquidGlassFactory.invalidateCache(for: rightGlass)
        LiquidGlassFactory.invalidateCache(for: sortCancelGlass)
        LiquidGlassFactory.invalidateCache(for: sortDoneGlass)
        LiquidGlassFactory.invalidateCache(for: segmentGlass)
        apply(state, immediate: true)
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        UIView.performWithoutAnimation {
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            layoutControls()
            CATransaction.commit()
        }
    }

    private func layoutControls() {
        let clipW = state.clipRight > 0 ? min(bounds.width, state.clipRight) : bounds.width
        clipView.frame = CGRect(x: 0, y: 0, width: clipW, height: bounds.height)
        glassContainer.frame = bounds
        let dx = isPreview ? state.offsetX : bounds.width * state.swipeProgress
        rowPassthrough.frame = glassContainer.contentView.bounds.offsetBy(dx: dx, dy: 0)

        let safe = window?.safeAreaInsets ?? safeAreaInsets
        let top = safe.top
        let leftInset = max(14, safe.left + 14)
        let rightInset = max(14, safe.right + 14)
        // Align vertically with iOS 26 nav bar (44pt bar height, or 28pt in compact landscape).
        let barH: CGFloat = (bounds.width > bounds.height && bounds.height < 500 && top <= 0) ? 48 : 44
        let barMidY = top + barH * 0.5
        let capH: CGFloat = 40

        let barTotalH = top + barH + 28
        collapsedBarBackdrop.frame = CGRect(x: 0, y: 0, width: bounds.width, height: barTotalH)
        collapsedBarMask.frame = collapsedBarBackdrop.bounds
        collapsedTitleLabel.frame = CGRect(x: 72, y: top, width: max(60, bounds.width - 144), height: barH)

        if !backGlass.isHidden {
            let title = state.backTitle == "__icon__" ? "" : state.backTitle
            let width: CGFloat
            if title.isEmpty {
                width = capH
            } else {
                let fitW = backButton.sizeThatFits(CGSize(width: 176, height: capH)).width
                let textW = (title as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: 15, weight: .semibold)]).width
                width = min(176, max(capH, max(ceil(fitW) + 4, ceil(textW) + 46)))
            }
            backGlass.frame = CGRect(x: leftInset, y: barMidY - capH * 0.5, width: max(capH, width), height: capH)
            backButton.frame = backGlass.contentView.bounds
        }

        if !drawerGlass.isHidden {
            drawerGlass.frame = CGRect(x: leftInset, y: barMidY - capH * 0.5, width: capH, height: capH)
            drawerButton.frame = drawerGlass.contentView.bounds
        }

        if !sortCancelGlass.isHidden {
            let w: CGFloat = 68
            sortCancelGlass.frame = CGRect(x: leftInset, y: barMidY - capH * 0.5, width: w, height: capH)
            sortCancelButton.frame = sortCancelGlass.contentView.bounds
        }
        if !sortDoneGlass.isHidden {
            let doneW: CGFloat = state.sortSending ? 92 : 68
            sortDoneGlass.frame = CGRect(x: bounds.width - rightInset - doneW, y: barMidY - capH * 0.5, width: doneW, height: capH)
            sortDoneButton.frame = sortDoneGlass.contentView.bounds
        }

        if !rightGlass.isHidden {
            switch state.rightKind {
            case "playlist_manage":
                let w: CGFloat = 86
                rightGlass.frame = CGRect(x: bounds.width - rightInset - w, y: barMidY - capH * 0.5, width: w, height: capH)
                let b = rightGlass.contentView.bounds
                playlistSearchBtn.frame = CGRect(x: 3, y: 0, width: 39, height: b.height)
                playlistDivider.frame = CGRect(x: b.midX - 0.5, y: 11, width: 1, height: b.height - 22)
                playlistMoreBtn.frame = CGRect(x: b.width - 42, y: 0, width: 39, height: b.height)
            case "playlist_search":
                rightGlass.frame = CGRect(x: bounds.width - rightInset - capH, y: barMidY - capH * 0.5, width: capH, height: capH)
                playlistSearchBtn.frame = rightGlass.contentView.bounds
            case "page_more":
                rightGlass.frame = CGRect(x: bounds.width - rightInset - capH, y: barMidY - capH * 0.5, width: capH, height: capH)
                pageMoreBtn.frame = rightGlass.contentView.bounds
            case "read_all":
                let text = state.rightLabel.isEmpty ? "全部已读" : state.rightLabel
                let h: CGFloat = capH
                let fitW = readAllBtn.sizeThatFits(CGSize(width: 240, height: h)).width
                let textW = (text as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: 13.5, weight: .semibold)]).width
                let w = max(96, max(ceil(fitW) + 6, ceil(textW) + 52))
                rightGlass.frame = CGRect(x: bounds.width - rightInset - w, y: barMidY - h * 0.5, width: w, height: h)
                readAllBtn.frame = rightGlass.contentView.bounds
            case "settings":
                let orb: CGFloat = 40
                // Align cleanly to the canonical 44pt nav bar center (top + 22) so Settings
                // never hangs 12pt below the collapsed "我的" title when scrolling.
                rightGlass.frame = CGRect(x: bounds.width - rightInset - orb, y: barMidY - orb * 0.5, width: orb, height: orb)
                settingsBtn.frame = rightGlass.contentView.bounds
            case "peer_profile":
                let orb: CGFloat = 40
                rightGlass.frame = CGRect(x: bounds.width - rightInset - orb, y: barMidY - orb * 0.5, width: orb, height: orb)
                peerProfileBtn.frame = rightGlass.contentView.bounds
            default:
                break
            }
        }

        if !segmentGlass.isHidden {
            let segLeft = max(16, safe.left + 16)
            let segRight = max(16, safe.right + 16)
            let segH: CGFloat = 40
            let segY = top + barH + 12
            let segW = max(120, bounds.width - segLeft - segRight)
            segmentGlass.frame = CGRect(x: segLeft, y: segY, width: segW, height: segH)
            layoutSegmentContent()
        }
    }

    private func rebuildSegmentButtonsIfNeeded(items: [String]) {
        guard items != segmentBuiltItems else { return }
        segmentBuiltItems = items
        for b in segmentButtons { b.removeFromSuperview() }
        for d in segmentDividers { d.removeFromSuperview() }
        for dot in segmentDots { dot.removeFromSuperview() }
        segmentButtons.removeAll()
        segmentDividers.removeAll()
        segmentDots.removeAll()

        let count = items.count
        if count > 1 {
            for _ in 1..<count {
                let div = UIView()
                div.isUserInteractionEnabled = false
                segmentGlass.contentView.addSubview(div)
                segmentDividers.append(div)
            }
        }
        segmentGlass.contentView.bringSubviewToFront(segmentSelectionPill)

        for (i, title) in items.enumerated() {
            let btn = UIButton(type: .custom)
            btn.tag = i
            btn.setTitle(title, for: .normal)
            btn.titleLabel?.lineBreakMode = .byClipping
            btn.titleLabel?.numberOfLines = 1
            btn.accessibilityLabel = title
            btn.addTarget(self, action: #selector(tapSegment(_:)), for: .touchUpInside)
            segmentGlass.contentView.addSubview(btn)
            segmentButtons.append(btn)

            let dot = UIView()
            dot.backgroundColor = UIColor(red: 0.98, green: 0.31, blue: 0.31, alpha: 1)
            dot.layer.cornerRadius = 3
            dot.isUserInteractionEnabled = false
            dot.isHidden = true
            segmentGlass.contentView.addSubview(dot)
            segmentDots.append(dot)
        }
    }

    private func updateSegmentAppearance(lifted: Bool) {
        let divColor = state.dark
            ? UIColor.white.withAlphaComponent(0.14)
            : UIColor(red: 0.24, green: 0.24, blue: 0.26, alpha: 0.14)
        for div in segmentDividers {
            div.backgroundColor = divColor
        }
        if state.dark {
            segmentSelectionPill.backgroundColor = UIColor.white.withAlphaComponent(lifted ? 0.24 : 0.16)
            segmentSelectionPill.layer.borderWidth = lifted ? 0.75 : 0
            segmentSelectionPill.layer.borderColor = UIColor.white.withAlphaComponent(0.28).cgColor
        } else {
            segmentSelectionPill.backgroundColor = lifted
                ? UIColor.white.withAlphaComponent(0.86)
                : UIColor.white.withAlphaComponent(0.76)
            segmentSelectionPill.layer.borderWidth = 0.5
            segmentSelectionPill.layer.borderColor = UIColor.white.withAlphaComponent(0.72).cgColor
            segmentSelectionPill.layer.shadowColor = UIColor.black.cgColor
            segmentSelectionPill.layer.shadowOpacity = 0.10
            segmentSelectionPill.layer.shadowRadius = 4
            segmentSelectionPill.layer.shadowOffset = CGSize(width: 0, height: 1.5)
        }

        let sel = max(0, min(segmentButtons.count - 1, state.segmentSelected))
        let activeColor: UIColor = state.dark ? .white : .label
        let mutedColor: UIColor = state.dark
            ? UIColor.white.withAlphaComponent(0.64)
            : UIColor.secondaryLabel
        for (i, btn) in segmentButtons.enumerated() {
            let on = (i == sel)
            btn.setTitleColor(on ? activeColor : mutedColor, for: .normal)
            btn.titleLabel?.font = .systemFont(ofSize: 13.5, weight: on ? .semibold : .medium)
            btn.accessibilityTraits = on ? [.button, .selected] : .button
            if i < segmentDots.count {
                let badge = i < state.segmentBadges.count ? state.segmentBadges[i] : 0
                segmentDots[i].isHidden = badge <= 0
            }
        }
    }

    private func layoutSegmentContent() {
        let count = segmentButtons.count
        guard count > 0 else { return }
        let b = segmentGlass.contentView.bounds
        guard b.width > 8, b.height > 8 else { return }
        let inset: CGFloat = 3
        let innerW = b.width - 2 * inset
        let innerH = b.height - 2 * inset
        let slotW = innerW / CGFloat(count)

        for (i, btn) in segmentButtons.enumerated() {
            let x = inset + CGFloat(i) * slotW
            btn.frame = CGRect(x: x, y: inset, width: slotW, height: innerH)
            if i < segmentDots.count {
                let title = btn.currentTitle ?? ""
                let tw = (title as NSString).size(withAttributes: [.font: btn.titleLabel?.font ?? UIFont.systemFont(ofSize: 13.5, weight: .semibold)]).width
                let dotX = min(x + slotW - 10, x + (slotW + tw) * 0.5 + 3)
                segmentDots[i].frame = CGRect(x: dotX, y: inset + 7, width: 6, height: 6)
            }
        }
        layoutSegmentPill()
    }

    private func layoutSegmentPill() {
        let count = segmentButtons.count
        guard count > 0 else { return }
        let b = segmentGlass.contentView.bounds
        guard b.width > 8, b.height > 8 else { return }
        let inset: CGFloat = 3
        let innerW = b.width - 2 * inset
        let innerH = b.height - 2 * inset
        let slotW = innerW / CGFloat(count)
        let slot: CGFloat
        if let drag = segmentDragSlot {
            slot = max(0, min(CGFloat(count - 1), drag))
        } else {
            slot = CGFloat(max(0, min(count - 1, state.segmentSelected)))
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

        for (i, div) in segmentDividers.enumerated() {
            let divX = inset + CGFloat(i + 1) * slotW
            div.frame = CGRect(x: divX - 0.4, y: 10, width: 0.8, height: b.height - 20)
            let touchesPill = divX >= pillFrame.minX - 4 && divX <= pillFrame.maxX + 4
            div.alpha = touchesPill ? 0 : 1
        }
    }

    @objc private func tapSegment(_ sender: UIButton) {
        let idx = sender.tag
        guard idx != state.segmentSelected else { return }
        ChromeHaptics.shared.selection()
        state.segmentSelected = idx
        updateSegmentAppearance(lifted: false)
        if !state.reduceMotion {
            let timing = UISpringTimingParameters(duration: 0.32, bounce: 0.16)
            let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
            anim.addAnimations {
                self.layoutSegmentPill()
            }
            anim.startAnimation()
        } else {
            layoutSegmentPill()
        }
        onSegmentSelected?(idx)
    }

    @objc private func handleSegmentPan(_ gr: UIPanGestureRecognizer) {
        let count = segmentButtons.count
        guard count > 1 else { return }
        let b = segmentGlass.contentView.bounds
        let inset: CGFloat = 3
        let innerW = max(1, b.width - 2 * inset)
        let slotW = innerW / CGFloat(count)
        let x = gr.location(in: segmentGlass.contentView).x
        let rawSlot = max(0, min(CGFloat(count - 1), (x - inset) / slotW - 0.5))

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
            let finalIdx = max(0, min(count - 1, Int(round(rawSlot))))
            segmentDragSlot = nil
            updateSegmentAppearance(lifted: false)
            let changed = finalIdx != state.segmentSelected
            if changed {
                state.segmentSelected = finalIdx
                updateSegmentAppearance(lifted: false)
                onSegmentSelected?(finalIdx)
            }
            if !state.reduceMotion {
                let timing = UISpringTimingParameters(duration: 0.30, bounce: 0.16)
                let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
                anim.addAnimations {
                    self.layoutSegmentPill()
                }
                anim.startAnimation()
            } else {
                layoutSegmentPill()
            }
        default:
            break
        }
    }

    @objc private func tapPeerProfile() {
        ChromeHaptics.shared.light()
        onPeerProfile?()
    }

    @objc private func tapBack() {
        ChromeHaptics.shared.light()
        onBack?()
    }

    @objc private func tapDrawerMenu() {
        ChromeHaptics.shared.light()
        onDrawerMenu?()
    }

    @objc private func tapPlaylistSearch() {
        ChromeHaptics.shared.light()
        onPlaylistSearch?()
    }

    @objc private func tapPlaylistMoreFallback() {
        let btn = state.rightKind == "page_more" ? pageMoreBtn : playlistMoreBtn
        guard !btn.showsMenuAsPrimaryAction else { return }
        ChromeHaptics.shared.light()
        let anchor = btn.convert(btn.bounds, to: window)
        onPlaylistMore?(anchor)
    }

    @objc private func tapReadAll() {
        ChromeHaptics.shared.light()
        onReadAll?()
    }

    @objc private func tapSettings() {
        ChromeHaptics.shared.light()
        onSettings?()
    }

    @objc private func tapSortCancel() {
        ChromeHaptics.shared.light()
        onSortCancel?()
    }

    @objc private func tapSortDone() {
        ChromeHaptics.shared.light()
        onSortDone?()
    }
}
