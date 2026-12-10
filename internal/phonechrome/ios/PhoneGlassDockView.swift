import UIKit

/// Native iOS 26 UIGlassContainerEffect bottom dock replicating Apple Music:
///   - Regular state: floating 56pt MiniPlayer glass capsule above the 4-tab
///     Liquid Glass capsule + 58pt Search orb (plus optional SortBar with 置顶/置底).
///   - Inline state (scroll-down minimization): Tab capsule morphs into a
///     56pt single-icon orb on the left while the MiniPlayer glides inline
///     between the tab orb and search orb with real UIGlassContainerEffect
///     liquid-surface fusion & separation.
///   - Eliminates nested glass-inside-glass artifacts on the tab selection pill.
///   - Supports landscape clamping, iPad wide floating dock, loading spinner,
///     zero-race tab drag & inline orb restore, and full VoiceOver support.
final class PhoneGlassDockView: PassthroughView, UIGestureRecognizerDelegate {
    struct TrackModel: Equatable {
        var trackId: Int64 = 0
        var title = ""
        var coverUrl = ""
        var coverKey = ""
        var playing = false
        var loading = false
        var hasTrack = false
        var backdropTopHex = "#24242c"
        var backdropBotHex = "#141418"
    }

    struct DockModel: Equatable {
        var visible = true
        var activeTab = 0
        var searchActive = false
        var inline = false
        var sorting = false
        var sortSelected = false
        var sortSending = false
        var dark = false
        var accentHex = "#e03131"
        var wide = false
        var reduceMotion = false
        var reduceTransparency = false
        var highContrast = false
    }

    private struct TabSpec {
        let title: String
        let symbol: String
    }

    private let tabs: [TabSpec] = [
        TabSpec(title: "推荐", symbol: "house.fill"),
        TabSpec(title: "播客", symbol: "dot.radiowaves.left.and.right"),
        TabSpec(title: "动态", symbol: "sparkles"),
        TabSpec(title: "我的", symbol: "person.fill"),
    ]

    // Callbacks
    var onSelectTab: ((Int) -> Void)?
    var onTapSearch: (() -> Void)?
    var onTapSortToTop: (() -> Void)?
    var onTapSortToEnd: (() -> Void)?
    var onTapPlayPause: (() -> Void)?
    var onTapNext: (() -> Void)?
    var onSwipeSkip: ((Int) -> Void)?
    var onRequestOpenPlayer: (() -> Void)?
    var onInteractivePullBegan: (() -> Void)?
    var onInteractivePullChanged: ((CGFloat) -> Void)?
    var onInteractivePullEnded: ((CGFloat, CGFloat) -> Void)?
    var onInlineChanged: ((Bool) -> Void)?
    var onArtworkLoaded: ((Int64, UIImage?) -> Void)?

    private(set) var dock = DockModel()
    private(set) var track = TrackModel()

    // Root native Liquid Glass container for automatic liquid fusion between nearby capsules.
    private let glassContainer = UIVisualEffectView(effect: nil)
    private let contentPassthrough = PassthroughView()

    // Sort bar (with 置顶 + 置底 actions)
    private let sortGlass = UIVisualEffectView(effect: nil)
    private let sortLabel = UILabel()
    private let sortTopButton = UIButton(type: .system)
    private let sortEndButton = UIButton(type: .system)

    // Mini player capsule
    let miniGlass = UIVisualEffectView(effect: nil)
    private let miniSlideContainer = UIView()
    let miniArtworkView = UIImageView()
    private let miniArtPlaceholder = UIImageView()
    let miniTitleView = MarqueeTitleView()
    let miniPlayButton = PlayPauseMorphButton()
    private let miniNextButton = SkipNudgeButton(symbolName: "forward.fill", direction: 1, accessibilityLabel: "下一首", pointSize: 16.5)
    private var miniTapGesture: UITapGestureRecognizer!
    private var miniPanGesture: UIPanGestureRecognizer!

    // Tab bar capsule (clean translucent selection pill — no muddy nested glass)
    private let tabGlass = UIVisualEffectView(effect: nil)
    private let tabSelectionPill = UIView()
    private var tabButtons: [UIControl] = []
    private var tabIcons: [UIImageView] = []
    private var tabLabels: [UILabel] = []
    private let collapsedTabIcon = UIImageView()
    private let collapsedTabTap = UIButton(type: .custom)

    // Search orb
    private let searchGlass = UIVisualEffectView(effect: nil)
    private let searchButton = UIButton(type: .system)

    // Interactive gesture state & race guards
    private var tabDragSlot: CGFloat?
    private var tabDragLastIndex = -1
    private var inlineOverrideUntil: CFTimeInterval = 0
    private var inlineOverrideValue: Bool = false
    private var dockVisible = true

    private enum MiniPanAxis { case none, verticalUp, horizontal }
    private var miniPanAxis: MiniPanAxis = .none

    // Current decoded artwork image for shared-element flight handoff
    private(set) var currentArtworkImage: UIImage?
    private var currentArtworkTrackID: Int64 = 0

    override init(frame: CGRect) {
        super.init(frame: frame)
        glassContainer.backgroundColor = .clear
        addSubview(glassContainer)
        glassContainer.contentView.addSubview(contentPassthrough)

        setupSortBar()
        setupMiniPlayer()
        setupTabCapsule()
        setupSearchOrb()
    }

    required init?(coder: NSCoder) { fatalError() }

    private func setupSortBar() {
        sortLabel.font = .systemFont(ofSize: 13, weight: .semibold)
        sortLabel.lineBreakMode = .byTruncatingTail

        for (btn, title, label, sel) in [
            (sortTopButton, "置顶", "移到歌单顶部", #selector(tapSortToTop)),
            (sortEndButton, "置底", "移到歌单底部", #selector(tapSortToEnd)),
        ] {
            btn.setTitle(title, for: .normal)
            btn.titleLabel?.font = .systemFont(ofSize: 13, weight: .semibold)
            btn.layer.cornerCurve = .continuous
            btn.accessibilityLabel = label
            btn.addTarget(self, action: sel, for: .touchUpInside)
            sortGlass.contentView.addSubview(btn)
        }
        sortGlass.contentView.addSubview(sortLabel)
        sortGlass.isHidden = true
        contentPassthrough.addSubview(sortGlass)
    }

    private func setupMiniPlayer() {
        miniSlideContainer.backgroundColor = .clear
        miniSlideContainer.isAccessibilityElement = true
        miniSlideContainer.accessibilityTraits = .button
        miniSlideContainer.accessibilityLabel = "打开正在播放"
        miniGlass.contentView.addSubview(miniSlideContainer)

        miniArtworkView.contentMode = .scaleAspectFill
        miniArtworkView.clipsToBounds = true
        miniArtworkView.layer.cornerRadius = 8
        miniArtworkView.layer.cornerCurve = .continuous
        miniArtworkView.backgroundColor = UIColor.secondarySystemFill
        miniSlideContainer.addSubview(miniArtworkView)

        miniArtPlaceholder.image = UIImage(systemName: "music.note", withConfiguration: UIImage.SymbolConfiguration(pointSize: 16, weight: .semibold))
        miniArtPlaceholder.contentMode = .center
        miniArtPlaceholder.tintColor = .secondaryLabel
        miniArtworkView.addSubview(miniArtPlaceholder)

        miniSlideContainer.addSubview(miniTitleView)

        miniPlayButton.glyphPointSize = 18
        miniPlayButton.onTap = { [weak self] in self?.onTapPlayPause?() }
        miniGlass.contentView.addSubview(miniPlayButton)

        miniNextButton.onTap = { [weak self] in self?.onTapNext?() }
        miniGlass.contentView.addSubview(miniNextButton)

        miniTapGesture = UITapGestureRecognizer(target: self, action: #selector(handleMiniTap(_:)))
        miniTapGesture.delegate = self
        miniGlass.addGestureRecognizer(miniTapGesture)

        miniPanGesture = UIPanGestureRecognizer(target: self, action: #selector(handleMiniPan(_:)))
        miniPanGesture.delegate = self
        miniGlass.addGestureRecognizer(miniPanGesture)

        miniGlass.isHidden = true
        contentPassthrough.addSubview(miniGlass)
    }

    private func setupTabCapsule() {
        tabSelectionPill.isUserInteractionEnabled = false
        tabSelectionPill.layer.cornerCurve = .continuous
        tabGlass.contentView.addSubview(tabSelectionPill)

        for (i, tab) in tabs.enumerated() {
            let btn = UIControl()
            btn.tag = i
            btn.accessibilityLabel = tab.title
            btn.accessibilityTraits = .button
            btn.addTarget(self, action: #selector(tapTabButton(_:)), for: .touchUpInside)

            let iv = UIImageView()
            iv.image = UIImage(systemName: tab.symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: 18, weight: .semibold))
            iv.contentMode = .scaleAspectFit
            iv.isUserInteractionEnabled = false

            let lbl = UILabel()
            lbl.text = tab.title
            lbl.font = .systemFont(ofSize: 10, weight: .semibold)
            lbl.textAlignment = .center
            lbl.isUserInteractionEnabled = false

            btn.addSubview(iv)
            btn.addSubview(lbl)
            tabGlass.contentView.addSubview(btn)
            tabButtons.append(btn)
            tabIcons.append(iv)
            tabLabels.append(lbl)
        }

        collapsedTabIcon.contentMode = .scaleAspectFit
        collapsedTabIcon.isUserInteractionEnabled = false
        collapsedTabIcon.alpha = 0
        tabGlass.contentView.addSubview(collapsedTabIcon)

        collapsedTabTap.accessibilityLabel = "展开导航栏"
        collapsedTabTap.addTarget(self, action: #selector(tapCollapsedTabOrb), for: .touchUpInside)
        collapsedTabTap.isHidden = true
        tabGlass.contentView.addSubview(collapsedTabTap)

        let tabPan = UIPanGestureRecognizer(target: self, action: #selector(handleTabPan(_:)))
        tabPan.delegate = self
        tabGlass.addGestureRecognizer(tabPan)

        contentPassthrough.addSubview(tabGlass)
    }

    private func setupSearchOrb() {
        searchButton.setImage(
            UIImage(systemName: "magnifyingglass", withConfiguration: UIImage.SymbolConfiguration(pointSize: 20, weight: .semibold)),
            for: .normal
        )
        searchButton.accessibilityLabel = "搜索歌曲、歌手、播客"
        searchButton.addTarget(self, action: #selector(tapSearch), for: .touchUpInside)
        searchGlass.contentView.addSubview(searchButton)
        contentPassthrough.addSubview(searchGlass)
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard !isHidden, alpha > 0.01, isUserInteractionEnabled else { return nil }
        for glass in [sortGlass, miniGlass, tabGlass, searchGlass] {
            guard !glass.isHidden, glass.alpha > 0.01 else { continue }
            let local = convert(point, to: glass)
            if glass.bounds.contains(local) {
                return glass.hitTest(local, with: event) ?? glass
            }
        }
        return nil
    }

    // MARK: - UIGestureRecognizerDelegate

    func gestureRecognizer(_ gr: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        // Exclude play/next buttons ONLY for tap (so panning/pulling anywhere on
        // the mini player still opens Now Playing or skips tracks seamlessly).
        if gr === miniTapGesture {
            let pPlay = touch.location(in: miniPlayButton)
            if !miniPlayButton.isHidden && miniPlayButton.bounds.insetBy(dx: -4, dy: -4).contains(pPlay) {
                return false
            }
            let pNext = touch.location(in: miniNextButton)
            if !miniNextButton.isHidden && miniNextButton.alpha > 0.1 && miniNextButton.bounds.insetBy(dx: -4, dy: -4).contains(pNext) {
                return false
            }
        }
        if gr.view === tabGlass && effectiveInline {
            return false
        }
        return true
    }

    override func gestureRecognizerShouldBegin(_ gr: UIGestureRecognizer) -> Bool {
        if let pan = gr as? UIPanGestureRecognizer, pan.view === tabGlass {
            let v = pan.velocity(in: tabGlass)
            return abs(v.x) > abs(v.y) && !effectiveInline
        }
        if gr === miniPanGesture {
            let v = miniPanGesture.velocity(in: self)
            // Fail downward pans so scroll views beneath the mini player aren't blocked.
            if abs(v.y) > abs(v.x) && v.y > 0 {
                return false
            }
        }
        return true
    }

    private var effectiveInline: Bool {
        dock.inline && track.hasTrack && !dock.sorting
    }

    private var isLandscapePhone: Bool {
        bounds.width > bounds.height && bounds.height < 500
    }

    // MARK: - State updates

    func apply(dock incomingDock: DockModel, track nextTrack: TrackModel) {
        var nextDock = incomingDock
        // Prevent an in-flight stale Go sync from snapping back an explicit inline orb tap.
        if CACurrentMediaTime() < inlineOverrideUntil {
            nextDock.inline = inlineOverrideValue
        }

        let oldDock = dock
        let oldTrack = track
        let oldEffectiveInline = oldDock.inline && oldTrack.hasTrack && !oldDock.sorting
        dock = nextDock
        track = nextTrack
        let newEffectiveInline = effectiveInline

        let layoutAnimated = !nextDock.reduceMotion && (
            oldEffectiveInline != newEffectiveInline ||
            oldDock.sorting != nextDock.sorting ||
            oldTrack.hasTrack != nextTrack.hasTrack
        )
        let tabChanged = oldDock.activeTab != nextDock.activeTab || oldDock.searchActive != nextDock.searchActive

        LiquidGlassFactory.applyContainer(to: glassContainer, spacing: 12, reduceTransparency: nextDock.reduceTransparency)
        glassContainer.overrideUserInterfaceStyle = nextDock.dark ? .dark : .light
        let accent = UIColor(hexString: nextDock.accentHex)
        let fg: UIColor = nextDock.dark ? .white : .label

        // Track & MiniPlayer content
        miniGlass.isHidden = !nextTrack.hasTrack
        miniTitleView.reduceMotion = nextDock.reduceMotion
        miniTitleView.textColor = fg
        miniTitleView.setText(nextTrack.title)
        miniSlideContainer.accessibilityLabel = nextTrack.title.isEmpty ? "打开正在播放" : "正在播放 \(nextTrack.title)，轻点展开"
        miniPlayButton.reduceMotion = nextDock.reduceMotion
        miniPlayButton.tintColor = fg
        miniPlayButton.setPlaying(nextTrack.playing, loading: nextTrack.loading, animated: oldTrack.trackId == nextTrack.trackId && oldTrack.hasTrack)
        miniNextButton.reduceMotion = nextDock.reduceMotion
        miniNextButton.tintColor = fg

        if oldTrack.coverUrl != nextTrack.coverUrl || oldTrack.coverKey != nextTrack.coverKey || oldTrack.trackId != nextTrack.trackId {
            loadArtwork(url: nextTrack.coverUrl, coverKey: nextTrack.coverKey, trackId: nextTrack.trackId)
        }

        // Sort bar
        sortGlass.isHidden = !nextDock.sorting
        if nextDock.sorting {
            sortLabel.text = nextDock.sortSelected ? "长按拖动排序，或快捷置顶/置底" : "长按歌曲可拖动，点选可置顶/置底"
            sortLabel.textColor = nextDock.sortSelected ? fg : .secondaryLabel
            for btn in [sortTopButton, sortEndButton] {
                btn.isHidden = !nextDock.sortSelected
                btn.isEnabled = !nextDock.sortSending
                btn.alpha = nextDock.sortSending ? 0.4 : 1.0
                btn.setTitleColor(fg, for: .normal)
                btn.backgroundColor = fg.withAlphaComponent(nextDock.dark ? 0.14 : 0.08)
            }
        }

        // Tabs & Search
        let activeIdx = max(0, min(tabs.count - 1, nextDock.activeTab))
        for i in 0..<tabs.count {
            let selected = (i == activeIdx) && !nextDock.searchActive
            tabIcons[i].tintColor = selected ? accent : fg
            tabLabels[i].textColor = selected ? accent : fg
            tabButtons[i].accessibilityTraits = selected ? [.button, .selected] : .button
        }
        let collapsedSymbol = nextDock.searchActive ? "magnifyingglass" : tabs[activeIdx].symbol
        collapsedTabIcon.image = UIImage(
            systemName: collapsedSymbol,
            withConfiguration: UIImage.SymbolConfiguration(pointSize: 20, weight: .semibold)
        )
        collapsedTabIcon.tintColor = accent

        // Compute consistent corner radii matching layoutDockNow() so portrait/landscape never flickers.
        let miniRad: CGFloat = isLandscapePhone ? 25 : 28
        let tabRad: CGFloat = isLandscapePhone ? 25 : (newEffectiveInline ? 28 : 29)
        let searchRad: CGFloat = isLandscapePhone ? 25 : (newEffectiveInline ? 28 : 29)
        let sortRad: CGFloat = isLandscapePhone ? 22 : 24

        LiquidGlassFactory.applyGlass(
            to: miniGlass,
            clear: false,
            interactive: true,
            tint: nil,
            dark: nextDock.dark,
            cornerRadius: miniRad,
            reduceTransparency: nextDock.reduceTransparency,
            highContrast: nextDock.highContrast
        )
        LiquidGlassFactory.applyGlass(
            to: tabGlass,
            clear: false,
            interactive: true,
            tint: nil,
            dark: nextDock.dark,
            cornerRadius: tabRad,
            reduceTransparency: nextDock.reduceTransparency,
            highContrast: nextDock.highContrast
        )
        LiquidGlassFactory.applyGlass(
            to: searchGlass,
            clear: false,
            interactive: true,
            tint: nextDock.searchActive ? accent.withAlphaComponent(0.86) : nil,
            dark: nextDock.dark,
            cornerRadius: searchRad,
            reduceTransparency: nextDock.reduceTransparency,
            highContrast: nextDock.highContrast
        )
        searchButton.tintColor = nextDock.searchActive ? .white : fg

        if nextDock.sorting {
            LiquidGlassFactory.applyGlass(
                to: sortGlass,
                clear: false,
                interactive: false,
                tint: nil,
                dark: nextDock.dark,
                cornerRadius: sortRad,
                reduceTransparency: nextDock.reduceTransparency,
                highContrast: nextDock.highContrast
            )
        }

        updateSelectionPillAppearance(lifted: tabDragSlot != nil)

        // Visibility transition without clobbering an in-flight fade animation.
        if nextDock.visible != dockVisible {
            dockVisible = nextDock.visible
            let targetAlpha: CGFloat = nextDock.visible ? 1.0 : 0.0
            isUserInteractionEnabled = nextDock.visible
            if nextDock.reduceMotion {
                alpha = targetAlpha
                isHidden = !nextDock.visible
            } else {
                if nextDock.visible { isHidden = false }
                UIView.animate(withDuration: 0.20, delay: 0, options: [.beginFromCurrentState, .curveEaseOut]) {
                    self.alpha = targetAlpha
                } completion: { _ in
                    if !self.dockVisible { self.isHidden = true }
                }
            }
        }

        if layoutAnimated {
            let timing = UISpringTimingParameters(duration: 0.42, bounce: 0.14)
            let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
            anim.addAnimations {
                self.layoutDockNow()
            }
            anim.startAnimation()
        } else if tabChanged && !nextDock.reduceMotion && tabDragSlot == nil {
            let timing = UISpringTimingParameters(duration: 0.34, bounce: 0.18)
            let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
            anim.addAnimations {
                self.layoutSelectionPill()
            }
            anim.startAnimation()
        } else {
            setNeedsLayout()
        }
    }

    func refreshForAccessibility() {
        LiquidGlassFactory.invalidateCache(for: glassContainer)
        LiquidGlassFactory.invalidateCache(for: miniGlass)
        LiquidGlassFactory.invalidateCache(for: tabGlass)
        LiquidGlassFactory.invalidateCache(for: searchGlass)
        LiquidGlassFactory.invalidateCache(for: sortGlass)
        apply(dock: dock, track: track)
    }

    func reloadArtworkIfMatching(key: String) {
        guard !key.isEmpty, track.coverKey == key else { return }
        loadArtwork(url: track.coverUrl, coverKey: track.coverKey, trackId: track.trackId)
    }

    private func updateSelectionPillAppearance(lifted: Bool) {
        // Clean luminous highlight capsule inside tabGlass (never nested UIGlassEffect
        // inside UIGlassEffect, which causes muddy gray artifacts on iOS 26).
        if dock.dark {
            tabSelectionPill.backgroundColor = UIColor.white.withAlphaComponent(lifted ? 0.22 : 0.14)
            tabSelectionPill.layer.borderWidth = lifted ? 0.75 : 0
            tabSelectionPill.layer.borderColor = UIColor.white.withAlphaComponent(0.28).cgColor
        } else {
            tabSelectionPill.backgroundColor = lifted
                ? UIColor.white.withAlphaComponent(0.72)
                : UIColor(red: 0.47, green: 0.49, blue: 0.54, alpha: 0.14)
            tabSelectionPill.layer.borderWidth = lifted ? 0.75 : 0
            tabSelectionPill.layer.borderColor = UIColor.white.withAlphaComponent(0.70).cgColor
        }
    }

    private func loadArtwork(url: String, coverKey: String, trackId: Int64) {
        // Immediately clear stale previous-track artwork if not cached synchronously
        // so opening Now Playing right after skipping never flies the old cover.
        let cached = (!coverKey.isEmpty ? ChromeArtworkCache.shared.cached(key: coverKey) : nil)
            ?? (!url.isEmpty ? ChromeArtworkCache.shared.cached(key: url) : nil)
        if let cached {
            currentArtworkImage = cached
            currentArtworkTrackID = trackId
            miniArtworkView.image = cached
            miniArtPlaceholder.isHidden = true
            onArtworkLoaded?(trackId, cached)
            return
        }
        if currentArtworkTrackID != trackId {
            currentArtworkImage = nil
            currentArtworkTrackID = trackId
            miniArtworkView.image = nil
            miniArtPlaceholder.isHidden = false
            onArtworkLoaded?(trackId, nil)
        }
        guard !url.isEmpty || !coverKey.isEmpty else { return }
        ChromeArtworkCache.shared.load(urlString: url, coverKey: coverKey) { [weak self] image in
            guard let self, self.track.trackId == trackId else { return }
            self.currentArtworkImage = image
            self.currentArtworkTrackID = trackId
            self.miniArtworkView.image = image
            self.miniArtPlaceholder.isHidden = image != nil
            self.onArtworkLoaded?(trackId, image)
        }
    }

    /// Apple Music Liquid Glass Catch: subtle elastic landing swell when Now Playing returns home.
    /// Always called AFTER the artwork has atomically handed back into `miniArtworkView` so the
    /// artwork swells together with the glass capsule instead of detaching outside it.
    func triggerGlassCatch() {
        guard !dock.reduceMotion, !miniGlass.isHidden else { return }
        miniGlass.layer.removeAnimation(forKey: "glassCatch")
        UIView.animate(
            withDuration: 0.09,
            delay: 0,
            options: [.beginFromCurrentState, .allowUserInteraction, .curveEaseOut]
        ) {
            self.miniGlass.transform = CGAffineTransform(scaleX: 1.032, y: 1.028)
        } completion: { _ in
            let timing = UISpringTimingParameters(duration: 0.34, bounce: 0.32)
            let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
            anim.addAnimations {
                self.miniGlass.transform = .identity
            }
            anim.startAnimation()
        }
    }

    func setMiniPlayerHiddenForFlight(_ hidden: Bool) {
        miniGlass.alpha = hidden ? 0 : 1
        miniArtworkView.alpha = 1
        miniArtPlaceholder.alpha = 1
        miniTitleView.paused = hidden
    }

    func setMiniArtworkHiddenForFlight(_ hidden: Bool) {
        let a: CGFloat = hidden ? 0 : 1
        miniArtworkView.alpha = a
        miniArtPlaceholder.alpha = a
    }

    func setMiniGlassAlpha(_ alpha: CGFloat) {
        miniGlass.alpha = alpha
        miniTitleView.paused = alpha < 0.5
    }

    /// Unscaled resting mini-player frame inside the underlay's local coordinate space.
    /// Converting to `underlay` (an ancestor of `self`) deliberately excludes `underlay.transform`
    /// (the 0.92x background scale while Now Playing is open) and excludes `miniGlass.transform`
    /// (Glass Catch), so open/close cover flights always target the exact 1:1 resting pixels.
    func miniPlayerFrame(in underlay: UIView) -> CGRect {
        let sz = miniGlass.bounds.size
        guard sz.width > 1, sz.height > 1 else { return .zero }
        let centerInSelf = miniGlass.superview?.convert(miniGlass.center, to: self) ?? miniGlass.center
        let originInSelf = CGPoint(x: centerInSelf.x - sz.width * 0.5, y: centerInSelf.y - sz.height * 0.5)
        let originInUnderlay = (underlay === self || isDescendant(of: underlay))
            ? convert(originInSelf, to: underlay)
            : originInSelf
        return CGRect(origin: originInUnderlay, size: sz)
    }

    func miniArtworkFrame(in underlay: UIView) -> CGRect {
        let mf = miniPlayerFrame(in: underlay)
        guard mf.width > 1, mf.height > 1 else { return .zero }
        let af = miniArtworkView.frame
        return CGRect(x: mf.minX + af.minX, y: mf.minY + af.minY, width: af.width, height: af.height)
    }

    // MARK: - Layout

    override func layoutSubviews() {
        super.layoutSubviews()
        glassContainer.frame = bounds
        contentPassthrough.frame = glassContainer.contentView.bounds
        layoutDockNow()
    }

    private func layoutDockNow() {
        let w = bounds.width
        let h = bounds.height
        guard w > 0, h > 0 else { return }

        let safeL = safeAreaInsets.left
        let safeR = safeAreaInsets.right
        let safeB = safeAreaInsets.bottom
        let usableW = w - safeL - safeR
        let maxDockW: CGFloat = dock.wide ? 460.0 : 560.0
        let inset = max(16.0, (usableW - maxDockW) * 0.5)
        let totalW = min(usableW - 2 * inset, maxDockW)
        let leftX = safeL + inset
        let foot = max(10.0, safeB - 14.0)
        let landscapePhone = isLandscapePhone
        let inline = effectiveInline

        if landscapePhone {
            // Single-row compact landscape dock (50pt tall), clamped so capsules never overlap.
            let rowH: CGFloat = 50
            let gap: CGFloat = 8
            let landFoot = max(8.0, safeB - 10.0)
            let y = h - landFoot - rowH
            let landW = min(usableW - 24, 680)
            let landLeft = safeL + (usableW - landW) * 0.5

            searchGlass.frame = CGRect(x: landLeft + landW - rowH, y: y, width: rowH, height: rowH)
            LiquidGlassFactory.applyCornerRadius(to: searchGlass, radius: rowH * 0.5)
            searchButton.frame = searchGlass.contentView.bounds

            if inline {
                tabGlass.frame = CGRect(x: landLeft, y: y, width: rowH, height: rowH)
                LiquidGlassFactory.applyCornerRadius(to: tabGlass, radius: rowH * 0.5)
                for btn in tabButtons { btn.isHidden = true; btn.alpha = 0 }
                tabSelectionPill.alpha = 0
                collapsedTabIcon.frame = tabGlass.contentView.bounds.insetBy(dx: 13, dy: 13)
                collapsedTabIcon.alpha = 1
                collapsedTabTap.frame = tabGlass.contentView.bounds
                collapsedTabTap.isHidden = false
            } else {
                let minMiniW: CGFloat = track.hasTrack ? 156 : 0
                let maxTabW = max(160, landW - rowH - gap - (track.hasTrack ? minMiniW + gap : 0))
                let tabW: CGFloat = track.hasTrack ? min(232, min(maxTabW, landW * 0.38)) : max(200, landW - rowH - gap)
                tabGlass.frame = CGRect(x: landLeft, y: y, width: tabW, height: rowH)
                LiquidGlassFactory.applyCornerRadius(to: tabGlass, radius: rowH * 0.5)
                collapsedTabIcon.alpha = 0
                collapsedTabTap.isHidden = true

                let pad: CGFloat = 4
                let innerW = max(1, tabW - 2 * pad)
                let slotW = innerW / CGFloat(tabs.count)
                let innerH = rowH - 2 * pad
                for i in 0..<tabs.count {
                    let btn = tabButtons[i]
                    btn.isHidden = false
                    btn.alpha = 1
                    btn.isUserInteractionEnabled = true
                    btn.frame = CGRect(x: pad + CGFloat(i) * slotW, y: pad, width: slotW, height: innerH)
                    tabIcons[i].frame = CGRect(x: (slotW - 20) * 0.5, y: (innerH - 20) * 0.5, width: 20, height: 20)
                    tabLabels[i].isHidden = true
                }
                layoutSelectionPill()
            }

            if track.hasTrack {
                let miniX = tabGlass.frame.maxX + gap
                let miniW = max(120, searchGlass.frame.minX - gap - miniX)
                miniGlass.frame = CGRect(x: miniX, y: y, width: miniW, height: rowH)
                LiquidGlassFactory.applyCornerRadius(to: miniGlass, radius: rowH * 0.5)
                layoutMiniContent(inline: miniW < 230)
            }
            if dock.sorting {
                let sortH: CGFloat = 44
                sortGlass.frame = CGRect(x: landLeft, y: y - gap - sortH, width: landW, height: sortH)
                LiquidGlassFactory.applyCornerRadius(to: sortGlass, radius: sortH * 0.5)
                layoutSortContent(btnHeight: 30)
            }
            return
        }

        if inline {
            let rowH: CGFloat = 56
            let y = h - foot - rowH
            let orbSize: CGFloat = 56
            let gap: CGFloat = 8

            tabGlass.frame = CGRect(x: leftX, y: y, width: orbSize, height: orbSize)
            LiquidGlassFactory.applyCornerRadius(to: tabGlass, radius: orbSize * 0.5)
            searchGlass.frame = CGRect(x: leftX + totalW - orbSize, y: y, width: orbSize, height: orbSize)
            LiquidGlassFactory.applyCornerRadius(to: searchGlass, radius: orbSize * 0.5)
            searchButton.frame = searchGlass.contentView.bounds

            let miniX = tabGlass.frame.maxX + gap
            let miniW = max(120, searchGlass.frame.minX - gap - miniX)
            miniGlass.frame = CGRect(x: miniX, y: y, width: miniW, height: rowH)
            LiquidGlassFactory.applyCornerRadius(to: miniGlass, radius: rowH * 0.5)

            for btn in tabButtons { btn.isHidden = true; btn.alpha = 0 }
            tabSelectionPill.alpha = 0
            collapsedTabIcon.frame = tabGlass.contentView.bounds.insetBy(dx: 14, dy: 14)
            collapsedTabIcon.alpha = 1
            collapsedTabTap.frame = tabGlass.contentView.bounds
            collapsedTabTap.isHidden = false

            layoutMiniContent(inline: true)
        } else {
            let tabH: CGFloat = 58
            let gap: CGFloat = 8
            let tabY = h - foot - tabH
            let tabW = max(120, totalW - tabH - gap)

            tabGlass.frame = CGRect(x: leftX, y: tabY, width: tabW, height: tabH)
            LiquidGlassFactory.applyCornerRadius(to: tabGlass, radius: tabH * 0.5)
            searchGlass.frame = CGRect(x: tabGlass.frame.maxX + gap, y: tabY, width: tabH, height: tabH)
            LiquidGlassFactory.applyCornerRadius(to: searchGlass, radius: tabH * 0.5)
            searchButton.frame = searchGlass.contentView.bounds

            collapsedTabIcon.alpha = 0
            collapsedTabTap.isHidden = true

            let pad: CGFloat = 4
            let innerW = max(1, tabW - 2 * pad)
            let slotW = innerW / CGFloat(tabs.count)
            let innerH = tabH - 2 * pad
            for i in 0..<tabs.count {
                let btn = tabButtons[i]
                btn.isHidden = false
                btn.alpha = 1
                btn.isUserInteractionEnabled = true
                btn.frame = CGRect(x: pad + CGFloat(i) * slotW, y: pad, width: slotW, height: innerH)
                tabIcons[i].frame = CGRect(x: (slotW - 22) * 0.5, y: 6, width: 22, height: 22)
                tabLabels[i].isHidden = false
                tabLabels[i].frame = CGRect(x: 2, y: 29, width: slotW - 4, height: 14)
            }
            layoutSelectionPill()

            var nextTopY = tabY - gap
            if track.hasTrack {
                let miniH: CGFloat = 56
                miniGlass.frame = CGRect(x: leftX, y: nextTopY - miniH, width: totalW, height: miniH)
                LiquidGlassFactory.applyCornerRadius(to: miniGlass, radius: miniH * 0.5)
                layoutMiniContent(inline: false)
                nextTopY = miniGlass.frame.minY - gap
            }

            if dock.sorting {
                let sortH: CGFloat = 48
                sortGlass.frame = CGRect(x: leftX, y: nextTopY - sortH, width: totalW, height: sortH)
                LiquidGlassFactory.applyCornerRadius(to: sortGlass, radius: sortH * 0.5)
                layoutSortContent(btnHeight: 34)
            }
        }
    }

    private func layoutSortContent(btnHeight: CGFloat) {
        let b = sortGlass.contentView.bounds
        let r = btnHeight * 0.5
        let btnW: CGFloat = 52
        let y = (b.height - btnHeight) * 0.5
        sortEndButton.layer.cornerRadius = r
        sortTopButton.layer.cornerRadius = r
        sortEndButton.frame = CGRect(x: b.width - 10 - btnW, y: y, width: btnW, height: btnHeight)
        sortTopButton.frame = CGRect(x: sortEndButton.frame.minX - 6 - btnW, y: y, width: btnW, height: btnHeight)
        let labelRight = dock.sortSelected ? sortTopButton.frame.minX - 10 : b.width - 16
        sortLabel.frame = CGRect(x: 16, y: 0, width: max(40, labelRight - 16), height: b.height)
    }

    private func layoutSelectionPill() {
        let show = !effectiveInline && (!dock.searchActive || tabDragSlot != nil)
        tabSelectionPill.alpha = show ? 1 : 0
        guard show else { return }
        let pad: CGFloat = 4
        let innerW = max(1, tabGlass.bounds.width - 2 * pad)
        let slotW = innerW / CGFloat(tabs.count)
        let slot = tabDragSlot ?? CGFloat(max(0, min(tabs.count - 1, dock.activeTab)))
        let lift: CGFloat = tabDragSlot != nil ? 1 : 0
        let growX: CGFloat = 2.0 * lift
        let growY: CGFloat = 1.0 * lift
        let x = pad + 1 + slot * slotW - growX
        let w = max(1, slotW - 2) + 2 * growX
        let h = (tabGlass.bounds.height - 2 * pad) + 2 * growY
        tabSelectionPill.frame = CGRect(x: x, y: pad - growY, width: w, height: h)
        tabSelectionPill.layer.cornerRadius = h * 0.5
    }

    private func layoutMiniContent(inline: Bool) {
        let b = miniGlass.contentView.bounds
        let padX: CGFloat = inline ? 8 : 10
        let artSize: CGFloat = inline ? 36 : 40
        let playSize: CGFloat = inline ? 38 : 42
        let nextSize: CGFloat = 40

        if inline {
            miniPlayButton.frame = CGRect(x: b.width - padX - playSize, y: (b.height - playSize) * 0.5, width: playSize, height: playSize)
            miniNextButton.frame = CGRect(x: b.width - padX, y: (b.height - nextSize) * 0.5, width: 0, height: nextSize)
            miniNextButton.alpha = 0
            miniNextButton.isUserInteractionEnabled = false
        } else {
            miniNextButton.frame = CGRect(x: b.width - padX - nextSize, y: (b.height - nextSize) * 0.5, width: nextSize, height: nextSize)
            miniNextButton.alpha = 1
            miniNextButton.isUserInteractionEnabled = true
            miniPlayButton.frame = CGRect(x: miniNextButton.frame.minX - playSize, y: (b.height - playSize) * 0.5, width: playSize, height: playSize)
        }

        let contentW = max(40, miniPlayButton.frame.minX - 4)
        miniSlideContainer.frame = CGRect(x: 0, y: 0, width: contentW, height: b.height)

        miniArtworkView.frame = CGRect(x: padX, y: (b.height - artSize) * 0.5, width: artSize, height: artSize)
        miniArtworkView.layer.cornerRadius = inline ? 7 : 8
        miniArtPlaceholder.frame = miniArtworkView.bounds

        let titleX = miniArtworkView.frame.maxX + (inline ? 8 : 10)
        let titleW = max(10, contentW - titleX - 4)
        let titleH: CGFloat = 22
        miniTitleView.font = .systemFont(ofSize: inline ? 14 : 15, weight: .semibold)
        miniTitleView.frame = CGRect(x: titleX, y: (b.height - titleH) * 0.5, width: titleW, height: titleH)
    }

    // MARK: - Actions & Gestures

    @objc private func tapTabButton(_ sender: UIControl) {
        ChromeHaptics.shared.selection()
        dock.activeTab = sender.tag
        dock.searchActive = false
        onSelectTab?(sender.tag)
    }

    @objc private func tapCollapsedTabOrb() {
        ChromeHaptics.shared.light()
        inlineOverrideValue = false
        inlineOverrideUntil = CACurrentMediaTime() + 0.45
        dock.inline = false
        onInlineChanged?(false)
        if !dock.reduceMotion {
            let timing = UISpringTimingParameters(duration: 0.42, bounce: 0.14)
            let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
            anim.addAnimations { self.layoutDockNow() }
            anim.startAnimation()
        } else {
            setNeedsLayout()
        }
    }

    @objc private func tapSearch() {
        ChromeHaptics.shared.light()
        onTapSearch?()
    }

    @objc private func tapSortToTop() {
        ChromeHaptics.shared.light()
        onTapSortToTop?()
    }

    @objc private func tapSortToEnd() {
        ChromeHaptics.shared.light()
        onTapSortToEnd?()
    }

    @objc private func handleMiniTap(_ gr: UITapGestureRecognizer) {
        guard gr.state == .ended else { return }
        ChromeHaptics.shared.light()
        onRequestOpenPlayer?()
    }

    @objc private func handleMiniPan(_ gr: UIPanGestureRecognizer) {
        let translation = gr.translation(in: self)
        let velocity = gr.velocity(in: self)

        switch gr.state {
        case .began:
            miniPanAxis = .none
        case .changed:
            if miniPanAxis == .none {
                let ax = abs(translation.x), ay = abs(translation.y)
                if max(ax, ay) >= 8 {
                    if ay > ax && translation.y < 0 {
                        miniPanAxis = .verticalUp
                        onInteractivePullBegan?()
                    } else if ax >= ay {
                        miniPanAxis = .horizontal
                    }
                }
            }
            switch miniPanAxis {
            case .verticalUp:
                onInteractivePullChanged?(max(0, -translation.y))
            case .horizontal:
                let dx = rubberband(translation.x, limit: 120) * 0.45
                miniSlideContainer.transform = CGAffineTransform(translationX: dx, y: 0)
            case .none:
                break
            }
        case .ended, .cancelled, .failed:
            let completed = gr.state == .ended
            switch miniPanAxis {
            case .verticalUp:
                onInteractivePullEnded?(completed ? max(0, -translation.y) : 0, completed ? -velocity.y : 0)
            case .horizontal:
                if completed && (abs(translation.x) >= 48 || abs(velocity.x) >= 800) {
                    ChromeHaptics.shared.selection()
                    onSwipeSkip?(translation.x < 0 ? 1 : -1)
                }
                if dock.reduceMotion {
                    miniSlideContainer.transform = .identity
                } else {
                    let timing = UISpringTimingParameters(duration: 0.30, bounce: 0.16)
                    let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
                    anim.addAnimations { self.miniSlideContainer.transform = .identity }
                    anim.startAnimation()
                }
            case .none:
                break
            }
            miniPanAxis = .none
        default:
            break
        }
    }

    @objc private func handleTabPan(_ gr: UIPanGestureRecognizer) {
        let pad: CGFloat = 4
        let slotW = max(1, (tabGlass.bounds.width - 2 * pad) / CGFloat(tabs.count))
        let p = gr.location(in: tabGlass)
        let rawSlot = (p.x - pad) / slotW - 0.5
        let clamped = max(0, min(CGFloat(tabs.count - 1), rawSlot))

        switch gr.state {
        case .began:
            tabDragSlot = clamped
            tabDragLastIndex = Int(round(clamped))
            updateSelectionPillAppearance(lifted: true)
            if dock.reduceMotion {
                layoutSelectionPill()
            } else {
                UIView.animate(withDuration: 0.14) { self.layoutSelectionPill() }
            }
        case .changed:
            tabDragSlot = clamped
            let nearest = Int(round(clamped))
            if nearest != tabDragLastIndex {
                tabDragLastIndex = nearest
                ChromeHaptics.shared.selection()
            }
            layoutSelectionPill()
        case .ended, .cancelled, .failed:
            let v = gr.velocity(in: tabGlass).x
            let projected = max(0, min(CGFloat(tabs.count - 1), clamped + (v * 0.10) / slotW))
            let target = Int(round(projected))
            tabDragSlot = nil
            tabDragLastIndex = -1
            updateSelectionPillAppearance(lifted: false)
            if gr.state == .ended {
                // Optimistically update local activeTab so pill springs directly to
                // target without bouncing back to the old tab waiting for Go.
                dock.activeTab = target
                dock.searchActive = false
                onSelectTab?(target)
            }
            if dock.reduceMotion {
                layoutSelectionPill()
            } else {
                let timing = UISpringTimingParameters(duration: 0.34, bounce: 0.18)
                let anim = UIViewPropertyAnimator(duration: 0, timingParameters: timing)
                anim.addAnimations { self.layoutSelectionPill() }
                anim.startAnimation()
            }
        default:
            break
        }
    }

    private func rubberband(_ x: CGFloat, limit: CGFloat) -> CGFloat {
        let ax = abs(x)
        let d = (ax * limit) / (ax + limit)
        return x < 0 ? -d : d
    }
}
