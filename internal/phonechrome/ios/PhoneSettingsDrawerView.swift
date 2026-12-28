import UIKit

/// Native 120Hz left-edge interactive Settings Drawer (`q5-left-drawer`) on
/// main root tabs (when `history.count == 0` so there is no swipe-back stack).
///
/// Triggered either by swiping right from the left screen edge or tapping the
/// top-left `≡` native Liquid Glass orb. Hosts real app settings with native
/// inline `UIMenu` pickers, `UISwitch`, inbox badge, and account sign-out.
final class PhoneSettingsDrawerView: UIView, UIGestureRecognizerDelegate {
    struct State: Equatable {
        var enabled = false
        var signedIn = false
        var nickname = ""
        var avatarURL = ""
        var level = 0
        var listenSongs = 0
        var inboxUnread = 0
        var playerStyle = ""
        var playerStyleLabel = "专辑封面"
        var transitionMode = "automix"
        var transitionLabel = "自动混音（AutoMix）"
        var quality = "exhigh"
        var qualityLabel = "极高"
        var interludeComments = true
        var cacheLimitMB = 1024
        var cacheLimitLabel = "1 GB"
        var cacheUsage = ""
        var appearance = "system"
        var appearanceLabel = "跟随系统"
        var dark = false
        var accentHex = "#ec4b4d"
        var reduceMotion = false
        var reduceTransparency = false
        var highContrast = false
    }

    var shouldDeferEdgeSwipe: (() -> Bool)?
    var onProgressChanged: ((CGFloat) -> Void)?
    var onOpened: (() -> Void)?
    var onProfileTapped: (() -> Void)?
    var onInboxTapped: (() -> Void)?
    var onSettingsTapped: (() -> Void)?
    var onSettingChanged: ((_ key: String, _ stringVal: String, _ boolVal: Bool, _ intVal: Int) -> Void)?
    var onSignOutTapped: (() -> Void)?
    var onLoginTapped: (() -> Void)?

    private var state = State()
    private var isOpen = false
    private var isDragging = false
    private var progress: CGFloat = 0
    private var dragStartProgress: CGFloat = 0
    private var animator: UIViewPropertyAnimator?
    private var lastAvatarURL = ""

    private let scrimView = UIView()
    private let panelView = UIView()
    private let panelBorder = UIView()
    private let scrollView = DrawerScrollView()
    private let contentStack = UIStackView()

    private let userBtn = UIControl()
    private let avatarView = UIImageView()
    private let avatarFallback = UIImageView()
    private let userNameLabel = UILabel()
    private let levelBadge = UILabel()
    private let userSubLabel = UILabel()
    private let userChevron = UIImageView()

    private let inboxCard = UIView()
    private let inboxRow = DrawerActionRow(symbol: "envelope", title: "消息中心")
    private let inboxBadge = UILabel()

    private let playbackCard = UIView()
    private let playerStyleRow = DrawerMenuRow(symbol: "opticaldisc", title: "播放页样式")
    private let transitionRow = DrawerMenuRow(symbol: "slider.vertical.3", title: "歌曲过渡")
    private let qualityRow = DrawerMenuRow(symbol: "headphones", title: "音质")
    private let interludeRow = DrawerSwitchRow(symbol: "sparkles", title: "间奏显示热评")

    private let systemCard = UIView()
    private let cacheRow = DrawerMenuRow(symbol: "internaldrive", title: "歌曲缓存")
    private let appearanceRow = DrawerMenuRow(symbol: "moon", title: "外观")
    private let settingsRow = DrawerActionRow(symbol: "gearshape", title: "全部设置")

    private let accountBtn = UIButton(type: .system)

    private var edgePan: UIScreenEdgePanGestureRecognizer!
    private var dismissPan: UIPanGestureRecognizer!

    var isDrawerActive: Bool { isOpen || isDragging || progress > 0.001 }

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        clipsToBounds = true

        scrimView.backgroundColor = UIColor.black.withAlphaComponent(0.56)
        scrimView.alpha = 0
        scrimView.isHidden = true
        scrimView.addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapScrim)))
        addSubview(scrimView)

        panelView.layer.cornerRadius = 24
        panelView.layer.cornerCurve = .continuous
        panelView.layer.maskedCorners = [.layerMaxXMinYCorner, .layerMaxXMaxYCorner]
        panelView.layer.shadowColor = UIColor.black.cgColor
        panelView.layer.shadowOpacity = 0.42
        panelView.layer.shadowRadius = 24
        panelView.layer.shadowOffset = CGSize(width: 8, height: 0)
        panelView.isHidden = true
        addSubview(panelView)

        panelBorder.isUserInteractionEnabled = false
        panelView.addSubview(panelBorder)

        scrollView.alwaysBounceVertical = true
        scrollView.showsVerticalScrollIndicator = false
        scrollView.contentInsetAdjustmentBehavior = .never
        scrollView.delaysContentTouches = true
        scrollView.canCancelContentTouches = true
        panelView.addSubview(scrollView)

        contentStack.axis = .vertical
        contentStack.spacing = 12
        scrollView.addSubview(contentStack)

        setupContents()

        dismissPan = UIPanGestureRecognizer(target: self, action: #selector(handleDismissPan(_:)))
        dismissPan.maximumNumberOfTouches = 1
        dismissPan.delegate = self
        addGestureRecognizer(dismissPan)
    }

    required init?(coder: NSCoder) { fatalError() }

    /// Attach the left-edge recognizer to the host container (above swipeBackHost)
    /// so swiping from the left edge works on any root tab while deferring to
    /// swipeBackHost whenever a pushed page is active.
    func installEdgeGesture(on hostView: UIView) {
        if edgePan != nil {
            edgePan.view?.removeGestureRecognizer(edgePan)
        }
        edgePan = UIScreenEdgePanGestureRecognizer(target: self, action: #selector(handleEdgePan(_:)))
        edgePan.edges = .left
        edgePan.cancelsTouchesInView = true
        edgePan.delaysTouchesBegan = false
        edgePan.delegate = self
        hostView.addGestureRecognizer(edgePan)
    }

    private func setupContents() {
        // User profile header
        userBtn.translatesAutoresizingMaskIntoConstraints = false
        userBtn.heightAnchor.constraint(equalToConstant: 56).isActive = true
        userBtn.addTarget(self, action: #selector(tapProfile), for: .touchUpInside)
        contentStack.addArrangedSubview(userBtn)

        avatarView.contentMode = .scaleAspectFill
        avatarView.clipsToBounds = true
        avatarView.layer.cornerRadius = 22
        avatarView.layer.borderWidth = 1
        avatarView.layer.borderColor = UIColor.white.withAlphaComponent(0.22).cgColor
        avatarView.isUserInteractionEnabled = false
        userBtn.addSubview(avatarView)

        avatarFallback.image = UIImage(systemName: "person.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 18, weight: .medium))
        avatarFallback.contentMode = .center
        avatarFallback.isUserInteractionEnabled = false
        avatarView.addSubview(avatarFallback)

        userNameLabel.font = .systemFont(ofSize: 16.5, weight: .bold)
        userNameLabel.lineBreakMode = .byTruncatingTail
        userNameLabel.isUserInteractionEnabled = false
        userBtn.addSubview(userNameLabel)

        levelBadge.font = .monospacedDigitSystemFont(ofSize: 11, weight: .semibold)
        levelBadge.textAlignment = .center
        levelBadge.layer.cornerRadius = 9
        levelBadge.layer.cornerCurve = .continuous
        levelBadge.clipsToBounds = true
        levelBadge.layer.borderWidth = 0.5
        levelBadge.isUserInteractionEnabled = false
        userBtn.addSubview(levelBadge)

        userSubLabel.font = .monospacedDigitSystemFont(ofSize: 12, weight: .regular)
        userSubLabel.lineBreakMode = .byTruncatingTail
        userSubLabel.isUserInteractionEnabled = false
        userBtn.addSubview(userSubLabel)

        userChevron.image = UIImage(systemName: "chevron.right", withConfiguration: UIImage.SymbolConfiguration(pointSize: 12, weight: .semibold))
        userChevron.contentMode = .scaleAspectFit
        userChevron.isUserInteractionEnabled = false
        userBtn.addSubview(userChevron)

        // Inbox card
        configureCard(inboxCard, rows: [inboxRow])
        inboxRow.onTap = { [weak self] in
            self?.close(animated: true)
            self?.onInboxTapped?()
        }
        inboxBadge.font = .monospacedDigitSystemFont(ofSize: 11, weight: .bold)
        inboxBadge.textColor = .white
        inboxBadge.textAlignment = .center
        inboxBadge.layer.cornerRadius = 9
        inboxBadge.clipsToBounds = true
        inboxBadge.isHidden = true
        inboxRow.accessorySlot.addSubview(inboxBadge)
        contentStack.addArrangedSubview(inboxCard)

        // Playback card
        configureCard(playbackCard, rows: [playerStyleRow, transitionRow, qualityRow, interludeRow])
        interludeRow.onToggle = { [weak self] on in
            self?.onSettingChanged?("interludeComments", "", on, 0)
        }
        contentStack.addArrangedSubview(playbackCard)

        // System card
        configureCard(systemCard, rows: [cacheRow, appearanceRow, settingsRow])
        settingsRow.onTap = { [weak self] in
            self?.close(animated: true)
            self?.onSettingsTapped?()
        }
        contentStack.addArrangedSubview(systemCard)

        // Sign out / Login button
        accountBtn.translatesAutoresizingMaskIntoConstraints = false
        accountBtn.heightAnchor.constraint(equalToConstant: 48).isActive = true
        accountBtn.titleLabel?.font = .systemFont(ofSize: 15, weight: .semibold)
        accountBtn.layer.cornerRadius = 15
        accountBtn.layer.cornerCurve = .continuous
        accountBtn.layer.borderWidth = 0.5
        accountBtn.addTarget(self, action: #selector(tapAccountAction), for: .touchUpInside)
        contentStack.addArrangedSubview(accountBtn)
    }

    private func configureCard(_ card: UIView, rows: [UIView]) {
        card.layer.cornerRadius = 16
        card.layer.cornerCurve = .continuous
        card.layer.borderWidth = 0.5
        card.clipsToBounds = true
        let stack = UIStackView(arrangedSubviews: rows)
        stack.axis = .vertical
        stack.spacing = 0
        stack.translatesAutoresizingMaskIntoConstraints = false
        card.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.topAnchor.constraint(equalTo: card.topAnchor),
            stack.leadingAnchor.constraint(equalTo: card.leadingAnchor),
            stack.trailingAnchor.constraint(equalTo: card.trailingAnchor),
            stack.bottomAnchor.constraint(equalTo: card.bottomAnchor),
        ])
    }

    private var drawerWidth: CGFloat {
        min(336, max(280, round(bounds.width * 0.82)))
    }

    override func hitTest(_ point: CGPoint, with event: UIEvent?) -> UIView? {
        guard isDrawerActive else { return nil }
        return super.hitTest(point, with: event)
    }

    func apply(_ next: State) {
        let old = state
        state = next
        if !next.enabled && isOpen && !isDragging {
            close(animated: false)
        }

        let dark = next.dark
        let accent = UIColor(hexString: next.accentHex)
        let panelBg = dark ? UIColor(red: 0.090, green: 0.090, blue: 0.110, alpha: 1) : UIColor(red: 0.961, green: 0.961, blue: 0.973, alpha: 1)
        let cardBg = dark ? UIColor(red: 0.145, green: 0.145, blue: 0.172, alpha: 1) : UIColor.white
        let textPrimary: UIColor = dark ? UIColor(red: 0.96, green: 0.96, blue: 0.97, alpha: 1) : UIColor(red: 0.114, green: 0.114, blue: 0.122, alpha: 1)
        let textSecondary: UIColor = dark ? UIColor(red: 0.92, green: 0.92, blue: 0.96, alpha: 0.60) : UIColor(red: 0.235, green: 0.235, blue: 0.263, alpha: 0.62)
        let sepColor: UIColor = dark ? UIColor.white.withAlphaComponent(0.07) : UIColor.black.withAlphaComponent(0.07)
        let pressColor: UIColor = dark ? UIColor.white.withAlphaComponent(0.06) : UIColor.black.withAlphaComponent(0.05)

        overrideUserInterfaceStyle = dark ? .dark : .light
        panelView.backgroundColor = panelBg
        panelBorder.backgroundColor = dark ? UIColor.white.withAlphaComponent(0.10) : UIColor.black.withAlphaComponent(0.08)

        // User header
        userNameLabel.text = next.signedIn && !next.nickname.isEmpty ? next.nickname : "立即登录"
        userNameLabel.textColor = textPrimary
        if next.signedIn && next.level > 0 {
            levelBadge.isHidden = false
            levelBadge.text = "Lv.\(next.level)"
            levelBadge.textColor = textPrimary
            levelBadge.backgroundColor = dark ? UIColor.white.withAlphaComponent(0.12) : UIColor.black.withAlphaComponent(0.06)
            levelBadge.layer.borderColor = (dark ? UIColor.white.withAlphaComponent(0.18) : UIColor.black.withAlphaComponent(0.10)).cgColor
        } else {
            levelBadge.isHidden = true
        }
        if next.signedIn {
            userSubLabel.text = next.listenSongs > 0 ? "累计听歌 \(next.listenSongs) 首" : "查看个人主页"
        } else {
            userSubLabel.text = "同步歌单、喜欢与云盘"
        }
        userSubLabel.textColor = textSecondary
        userChevron.tintColor = textSecondary.withAlphaComponent(0.6)
        avatarView.backgroundColor = dark ? UIColor.white.withAlphaComponent(0.08) : UIColor.black.withAlphaComponent(0.06)
        avatarFallback.tintColor = textSecondary
        if next.signedIn && !next.avatarURL.isEmpty {
            if lastAvatarURL != next.avatarURL {
                lastAvatarURL = next.avatarURL
                let urlStr = next.avatarURL
                ChromeArtworkCache.shared.load(urlString: urlStr, coverKey: "") { [weak self] img in
                    guard let self, self.state.avatarURL == urlStr else { return }
                    self.avatarView.image = img
                    self.avatarFallback.isHidden = img != nil
                }
            }
        } else {
            lastAvatarURL = ""
            avatarView.image = nil
            avatarFallback.isHidden = false
        }

        // Cards
        for card in [inboxCard, playbackCard, systemCard] {
            card.backgroundColor = cardBg
            card.layer.borderColor = sepColor.cgColor
        }

        inboxRow.applyTheme(textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, pressColor: pressColor, showSeparator: false)
        inboxBadge.backgroundColor = accent
        inboxBadge.isHidden = next.inboxUnread <= 0
        if next.inboxUnread > 0 {
            inboxBadge.text = next.inboxUnread > 99 ? "99+" : "\(next.inboxUnread)"
        }

        playerStyleRow.applyTheme(value: next.playerStyleLabel, textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, pressColor: pressColor, showSeparator: false)
        transitionRow.applyTheme(value: next.transitionLabel, textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, pressColor: pressColor, showSeparator: true)
        qualityRow.applyTheme(value: next.qualityLabel, textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, pressColor: pressColor, showSeparator: true)
        interludeRow.applyTheme(on: next.interludeComments, accent: accent, textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, showSeparator: true)

        let cacheDisplay = next.cacheUsage.isEmpty ? next.cacheLimitLabel : "\(next.cacheUsage) / \(next.cacheLimitLabel)"
        cacheRow.applyTheme(value: cacheDisplay, textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, pressColor: pressColor, showSeparator: false)
        appearanceRow.applyTheme(value: next.appearanceLabel, textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, pressColor: pressColor, showSeparator: true)
        settingsRow.applyTheme(textPrimary: textPrimary, textSecondary: textSecondary, sepColor: sepColor, pressColor: pressColor, showSeparator: true)

        // Rebuild UIMenus only when values change
        if old.playerStyle != next.playerStyle || playerStyleRow.menu == nil {
            playerStyleRow.menu = makeSingleSelectMenu(
                options: [("", "封面"), ("vinyl", "黑胶"), ("cassette", "磁带")],
                current: next.playerStyle
            ) { [weak self] val in
                self?.onSettingChanged?("playerStyle", val, false, 0)
            }
        }
        if old.transitionMode != next.transitionMode || transitionRow.menu == nil {
            transitionRow.menu = makeSingleSelectMenu(
                options: [("automix", "自动混音（AutoMix）"), ("gapless", "无缝衔接")],
                current: next.transitionMode
            ) { [weak self] val in
                self?.onSettingChanged?("transition", val, false, 0)
            }
        }
        if old.quality != next.quality || qualityRow.menu == nil {
            qualityRow.menu = makeSingleSelectMenu(
                options: [
                    ("standard", "标准（128k）"),
                    ("higher", "较高（192k）"),
                    ("exhigh", "极高（320k）"),
                    ("lossless", "无损（FLAC）"),
                    ("hires", "Hi-Res"),
                ],
                current: next.quality
            ) { [weak self] val in
                self?.onSettingChanged?("quality", val, false, 0)
            }
        }
        if old.cacheLimitMB != next.cacheLimitMB || cacheRow.menu == nil {
            let limits: [(Int, String)] = [(0, "关闭"), (1024, "1 GB"), (2048, "2 GB"), (5120, "5 GB"), (10240, "10 GB")]
            let limitActions = limits.map { mb, title in
                UIAction(title: title, state: mb == next.cacheLimitMB ? .on : .off) { [weak self] _ in
                    ChromeHaptics.shared.selection()
                    self?.onSettingChanged?("cacheLimit", "", false, mb)
                }
            }
            let clearAction = UIAction(title: "清除缓存", image: UIImage(systemName: "trash"), attributes: .destructive) { [weak self] _ in
                ChromeHaptics.shared.light()
                self?.onSettingChanged?("clearCache", "", false, 0)
            }
            cacheRow.menu = UIMenu(children: [
                UIMenu(title: "缓存上限", options: .displayInline, children: limitActions),
                UIMenu(options: .displayInline, children: [clearAction]),
            ])
        }
        if old.appearance != next.appearance || appearanceRow.menu == nil {
            appearanceRow.menu = makeSingleSelectMenu(
                options: [("system", "跟随系统"), ("light", "浅色"), ("dark", "深色")],
                current: next.appearance
            ) { [weak self] val in
                self?.onSettingChanged?("appearance", val, false, 0)
            }
        }

        // Account button
        accountBtn.backgroundColor = cardBg
        accountBtn.layer.borderColor = sepColor.cgColor
        if next.signedIn {
            accountBtn.setTitle("退出登录", for: .normal)
            accountBtn.setTitleColor(accent, for: .normal)
        } else {
            accountBtn.setTitle("登录网易云音乐", for: .normal)
            accountBtn.setTitleColor(accent, for: .normal)
        }

        setNeedsLayout()
    }

    private func makeSingleSelectMenu(options: [(String, String)], current: String, onPick: @escaping (String) -> Void) -> UIMenu {
        UIMenu(children: options.map { val, title in
            UIAction(title: title, state: val == current ? .on : .off) { _ in
                ChromeHaptics.shared.selection()
                onPick(val)
            }
        })
    }

    func open(animated: Bool) {
        guard state.enabled else { return }
        animator?.stopAnimation(true)
        animator = nil
        scrimView.isHidden = false
        panelView.isHidden = false
        setNeedsLayout()
        layoutIfNeeded()
        if progress <= 0.001 {
            setProgress(0, hideAtZero: false)
        }
        settle(to: 1, velocity: 0, animated: animated && !state.reduceMotion)
    }

    func close(animated: Bool) {
        animator?.stopAnimation(true)
        animator = nil
        settle(to: 0, velocity: 0, animated: animated && !state.reduceMotion)
    }

    private func setProgress(_ p: CGFloat, hideAtZero: Bool = true) {
        let clamped = max(0, min(1, p))
        progress = clamped
        let dw = drawerWidth
        if clamped > 0.001 {
            scrimView.isHidden = false
            panelView.isHidden = false
        } else if hideAtZero {
            scrimView.isHidden = true
            panelView.isHidden = true
        }
        scrimView.alpha = clamped
        panelView.transform = CGAffineTransform(translationX: -(1 - clamped) * (dw + 16), y: 0)
        onProgressChanged?(clamped)
    }

    private func settle(to target: CGFloat, velocity: CGFloat, animated: Bool) {
        animator?.stopAnimation(true)
        animator = nil
        let opening = !isOpen && target > 0.5
        isOpen = target > 0.5
        if opening { onOpened?() }
        if !animated {
            setProgress(target, hideAtZero: true)
            return
        }
        scrimView.isHidden = false
        panelView.isHidden = false
        let timing = UISpringTimingParameters(dampingRatio: 0.92, initialVelocity: CGVector(dx: max(-6, min(6, velocity)), dy: 0))
        let anim = UIViewPropertyAnimator(duration: 0.34, timingParameters: timing)
        anim.addAnimations {
            self.setProgress(target, hideAtZero: false)
        }
        anim.addCompletion { [weak self] pos in
            guard let self, pos == .end else { return }
            self.animator = nil
            self.setProgress(target, hideAtZero: true)
        }
        animator = anim
        anim.startAnimation()
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        guard bounds.width > 0, bounds.height > 0 else { return }
        let safe = window?.safeAreaInsets ?? safeAreaInsets
        let dw = drawerWidth
        scrimView.frame = bounds
        let savedTransform = panelView.transform
        panelView.transform = .identity
        panelView.frame = CGRect(x: 0, y: 0, width: dw, height: bounds.height)
        panelBorder.frame = CGRect(x: dw - 0.5, y: 0, width: 0.5, height: bounds.height)
        scrollView.frame = panelView.bounds

        let topPad = max(safe.top + 10, 28)
        let botPad = max(safe.bottom + 24, 32)
        let innerW = dw - 28
        contentStack.frame = CGRect(x: 14, y: topPad, width: innerW, height: contentStack.systemLayoutSizeFitting(CGSize(width: innerW, height: UIView.layoutFittingCompressedSize.height), withHorizontalFittingPriority: .required, verticalFittingPriority: .fittingSizeLevel).height)
        scrollView.contentSize = CGSize(width: dw, height: contentStack.frame.maxY + botPad)

        // Layout user header subviews
        avatarView.frame = CGRect(x: 2, y: 6, width: 44, height: 44)
        avatarFallback.frame = avatarView.bounds
        userChevron.frame = CGRect(x: innerW - 14, y: 21, width: 12, height: 14)
        let ux: CGFloat = 56
        let maxNameW = max(80, userChevron.frame.minX - 8 - ux)
        let lvW: CGFloat = levelBadge.isHidden ? 0 : (levelBadge.sizeThatFits(CGSize(width: 60, height: 18)).width + 12)
        let lvGap: CGFloat = levelBadge.isHidden ? 0 : 6
        let nameW = min(maxNameW - lvW - lvGap, ceil(userNameLabel.sizeThatFits(CGSize(width: maxNameW, height: 22)).width))
        userNameLabel.frame = CGRect(x: ux, y: 9, width: nameW, height: 21)
        if !levelBadge.isHidden {
            levelBadge.frame = CGRect(x: userNameLabel.frame.maxX + lvGap, y: 10.5, width: lvW, height: 18)
        }
        userSubLabel.frame = CGRect(x: ux, y: 32, width: maxNameW, height: 16)

        if !inboxBadge.isHidden {
            let txt = inboxBadge.text ?? ""
            let bw = max(18, ceil((txt as NSString).size(withAttributes: [.font: inboxBadge.font as Any]).width) + 10)
            inboxBadge.frame = CGRect(x: inboxRow.accessorySlot.bounds.width - bw, y: (inboxRow.accessorySlot.bounds.height - 18) * 0.5, width: bw, height: 18)
        }

        panelView.transform = savedTransform
        if !isDragging && animator == nil {
            setProgress(isOpen ? 1 : 0)
        }
    }

    // MARK: - Gestures

    override func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        if gestureRecognizer === edgePan {
            guard state.enabled, !isOpen else { return false }
            if shouldDeferEdgeSwipe?() == true { return false }
            let vel = edgePan.velocity(in: self)
            return vel.x >= 0 && vel.x >= abs(vel.y) * 0.6
        }
        if gestureRecognizer === dismissPan {
            guard isOpen, let pan = gestureRecognizer as? UIPanGestureRecognizer else { return false }
            let v = pan.velocity(in: self)
            return v.x < -30 && abs(v.x) > abs(v.y) * 1.2
        }
        return true
    }

    @objc private func handleEdgePan(_ gr: UIScreenEdgePanGestureRecognizer) {
        let dw = max(1, drawerWidth)
        let tx = gr.translation(in: self).x
        let vx = gr.velocity(in: self).x
        switch gr.state {
        case .began:
            animator?.stopAnimation(true)
            animator = nil
            isDragging = true
            dragStartProgress = progress
            gr.setTranslation(.zero, in: self)
            scrimView.isHidden = false
            panelView.isHidden = false
            setNeedsLayout()
            layoutIfNeeded()
            setProgress(dragStartProgress, hideAtZero: false)
        case .changed:
            setProgress(dragStartProgress + tx / dw, hideAtZero: false)
        case .ended, .cancelled, .failed:
            isDragging = false
            let shouldOpen = gr.state == .ended && (progress > 0.34 || vx > 380)
            settle(to: shouldOpen ? 1 : 0, velocity: vx / dw, animated: !state.reduceMotion)
        default:
            break
        }
    }

    @objc private func handleDismissPan(_ gr: UIPanGestureRecognizer) {
        let dw = max(1, drawerWidth)
        let tx = gr.translation(in: self).x
        let vx = gr.velocity(in: self).x
        switch gr.state {
        case .began:
            animator?.stopAnimation(true)
            animator = nil
            isDragging = true
            dragStartProgress = progress
            gr.setTranslation(.zero, in: self)
        case .changed:
            setProgress(dragStartProgress + tx / dw, hideAtZero: false)
        case .ended, .cancelled, .failed:
            isDragging = false
            let shouldClose = gr.state == .ended && (progress < 0.72 || vx < -360)
            settle(to: shouldClose ? 0 : 1, velocity: vx / dw, animated: !state.reduceMotion)
        default:
            break
        }
    }

    @objc private func tapScrim() {
        close(animated: true)
    }

    @objc private func tapProfile() {
        ChromeHaptics.shared.light()
        close(animated: true)
        if state.signedIn {
            onProfileTapped?()
        } else {
            onLoginTapped?()
        }
    }

    @objc private func tapAccountAction() {
        ChromeHaptics.shared.light()
        close(animated: true)
        if state.signedIn {
            onSignOutTapped?()
        } else {
            onLoginTapped?()
        }
    }
}

private final class DrawerScrollView: UIScrollView {
    override func touchesShouldCancel(in view: UIView) -> Bool {
        true
    }
}

private final class DrawerActionRow: UIControl {
    var onTap: (() -> Void)?
    let accessorySlot = UIView()
    private let iconView = UIImageView()
    private let titleLabel = UILabel()
    private let chevron = UIImageView()
    private let sep = UIView()
    private var pressColor = UIColor.white.withAlphaComponent(0.06)

    init(symbol: String, title: String) {
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        heightAnchor.constraint(equalToConstant: 48).isActive = true
        isAccessibilityElement = true
        accessibilityTraits = .button
        accessibilityLabel = title
        addTarget(self, action: #selector(handleTap), for: .touchUpInside)

        iconView.image = UIImage(systemName: symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: 16, weight: .medium))
        iconView.contentMode = .scaleAspectFit
        iconView.isUserInteractionEnabled = false
        addSubview(iconView)

        titleLabel.text = title
        titleLabel.font = .systemFont(ofSize: 14.5, weight: .medium)
        titleLabel.isUserInteractionEnabled = false
        addSubview(titleLabel)

        accessorySlot.isUserInteractionEnabled = false
        addSubview(accessorySlot)

        chevron.image = UIImage(systemName: "chevron.right", withConfiguration: UIImage.SymbolConfiguration(pointSize: 12, weight: .semibold))
        chevron.contentMode = .scaleAspectFit
        chevron.isUserInteractionEnabled = false
        addSubview(chevron)

        sep.isUserInteractionEnabled = false
        addSubview(sep)
    }

    required init?(coder: NSCoder) { fatalError() }

    override var isHighlighted: Bool {
        didSet { backgroundColor = isHighlighted ? pressColor : .clear }
    }

    func applyTheme(textPrimary: UIColor, textSecondary: UIColor, sepColor: UIColor, pressColor: UIColor, showSeparator: Bool) {
        self.pressColor = pressColor
        iconView.tintColor = textSecondary
        titleLabel.textColor = textPrimary
        chevron.tintColor = textSecondary.withAlphaComponent(0.55)
        sep.backgroundColor = sepColor
        sep.isHidden = !showSeparator
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width
        let h = bounds.height
        iconView.frame = CGRect(x: 12, y: (h - 20) * 0.5, width: 22, height: 20)
        chevron.frame = CGRect(x: w - 22, y: (h - 14) * 0.5, width: 10, height: 14)
        accessorySlot.frame = CGRect(x: chevron.frame.minX - 48, y: 0, width: 42, height: h)
        titleLabel.frame = CGRect(x: 42, y: 0, width: max(60, accessorySlot.frame.minX - 46), height: h)
        sep.frame = CGRect(x: 42, y: 0, width: w - 42, height: 0.5)
    }

    @objc private func handleTap() { onTap?() }
}

private final class DrawerMenuRow: UIButton {
    private let iconView = UIImageView()
    private let rowTitle = UILabel()
    private let valueLabel = UILabel()
    private let chevron = UIImageView()
    private let sep = UIView()
    private var pressColor = UIColor.white.withAlphaComponent(0.06)

    init(symbol: String, title: String) {
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        heightAnchor.constraint(equalToConstant: 48).isActive = true
        showsMenuAsPrimaryAction = true
        accessibilityLabel = title

        iconView.image = UIImage(systemName: symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: 16, weight: .medium))
        iconView.contentMode = .scaleAspectFit
        iconView.isUserInteractionEnabled = false
        addSubview(iconView)

        rowTitle.text = title
        rowTitle.font = .systemFont(ofSize: 14.5, weight: .medium)
        rowTitle.isUserInteractionEnabled = false
        addSubview(rowTitle)

        valueLabel.font = .monospacedDigitSystemFont(ofSize: 12.5, weight: .regular)
        valueLabel.textAlignment = .right
        valueLabel.lineBreakMode = .byTruncatingTail
        valueLabel.isUserInteractionEnabled = false
        addSubview(valueLabel)

        chevron.image = UIImage(systemName: "chevron.up.chevron.down", withConfiguration: UIImage.SymbolConfiguration(pointSize: 10.5, weight: .semibold))
        chevron.contentMode = .scaleAspectFit
        chevron.isUserInteractionEnabled = false
        addSubview(chevron)

        sep.isUserInteractionEnabled = false
        addSubview(sep)
    }

    required init?(coder: NSCoder) { fatalError() }

    override var isHighlighted: Bool {
        didSet { backgroundColor = isHighlighted ? pressColor : .clear }
    }

    func applyTheme(value: String, textPrimary: UIColor, textSecondary: UIColor, sepColor: UIColor, pressColor: UIColor, showSeparator: Bool) {
        self.pressColor = pressColor
        valueLabel.text = value
        iconView.tintColor = textSecondary
        rowTitle.textColor = textPrimary
        valueLabel.textColor = textSecondary
        chevron.tintColor = textSecondary.withAlphaComponent(0.55)
        sep.backgroundColor = sepColor
        sep.isHidden = !showSeparator
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width
        let h = bounds.height
        iconView.frame = CGRect(x: 12, y: (h - 20) * 0.5, width: 22, height: 20)
        chevron.frame = CGRect(x: w - 22, y: (h - 14) * 0.5, width: 10, height: 14)
        let valW = min(130, max(44, ceil(valueLabel.sizeThatFits(CGSize(width: 140, height: h)).width)))
        valueLabel.frame = CGRect(x: chevron.frame.minX - 5 - valW, y: 0, width: valW, height: h)
        rowTitle.frame = CGRect(x: 42, y: 0, width: max(60, valueLabel.frame.minX - 48), height: h)
        sep.frame = CGRect(x: 42, y: 0, width: w - 42, height: 0.5)
    }
}

private final class DrawerSwitchRow: UIView {
    var onToggle: ((Bool) -> Void)?
    private let iconView = UIImageView()
    private let titleLabel = UILabel()
    private let toggle = UISwitch()
    private let sep = UIView()

    init(symbol: String, title: String) {
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        heightAnchor.constraint(equalToConstant: 48).isActive = true

        iconView.image = UIImage(systemName: symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: 16, weight: .medium))
        iconView.contentMode = .scaleAspectFit
        addSubview(iconView)

        titleLabel.text = title
        titleLabel.font = .systemFont(ofSize: 14.5, weight: .medium)
        addSubview(titleLabel)

        toggle.transform = CGAffineTransform(scaleX: 0.84, y: 0.84)
        toggle.accessibilityLabel = title
        toggle.addTarget(self, action: #selector(handleToggle), for: .valueChanged)
        addSubview(toggle)

        addSubview(sep)
    }

    required init?(coder: NSCoder) { fatalError() }

    func applyTheme(on: Bool, accent: UIColor, textPrimary: UIColor, textSecondary: UIColor, sepColor: UIColor, showSeparator: Bool) {
        if toggle.isOn != on {
            toggle.setOn(on, animated: false)
        }
        toggle.onTintColor = accent
        iconView.tintColor = textSecondary
        titleLabel.textColor = textPrimary
        sep.backgroundColor = sepColor
        sep.isHidden = !showSeparator
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width
        let h = bounds.height
        iconView.frame = CGRect(x: 12, y: (h - 20) * 0.5, width: 22, height: 20)
        let sw = toggle.frame.width
        let sh = toggle.frame.height
        toggle.frame = CGRect(x: w - 12 - sw, y: (h - sh) * 0.5, width: sw, height: sh)
        titleLabel.frame = CGRect(x: 42, y: 0, width: max(60, toggle.frame.minX - 48), height: h)
        sep.frame = CGRect(x: 42, y: 0, width: w - 42, height: 0.5)
    }

    @objc private func handleToggle() {
        ChromeHaptics.shared.selection()
        onToggle?(toggle.isOn)
    }
}
