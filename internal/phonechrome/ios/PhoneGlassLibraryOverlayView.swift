import UIKit

/// Full-screen native UIKit 我的 page (`pageLibrary`) rendered inside a single
/// 120Hz `UIScrollView` on the UIKit main thread — zero Go/Metal cross-thread
/// scroll jitter, genuine iOS 26 `UIGlassEffect` controls, pull-to-stretch
/// atmospheric hero backdrop, rising rounded drawer, and NetEase Cloud Music
/// 3-tab collection switching (`创建歌单` / `收藏歌单` / `收藏专辑`).
final class PhoneGlassLibraryOverlayView: UIView, UIScrollViewDelegate {
    struct PlaylistItem: Equatable {
        var id: Int64 = 0
        var name = ""
        var coverURL = ""
        var trackCount = 0
        var creator = ""
        var saved = false
    }

    struct AlbumItem: Equatable {
        var id: Int64 = 0
        var name = ""
        var artist = ""
        var coverURL = ""
        var trackCount = 0
        var year = ""
    }

    struct State: Equatable {
        var visible = false
        var signedIn = false
        var userId: Int64 = 0
        var nickname = ""
        var avatarURL = ""
        var level = 0
        var follows = 0
        var followers = 0
        var listenSongs = 0
        var likedId: Int64 = 0
        var likedCoverURL = ""
        var likedCount = 0
        var heartModeActive = false
        var tabsSelected = 0 // 0 创建歌单, 1 收藏歌单, 2 收藏专辑
        var createdCount = 0
        var savedCount = 0
        var albumsCount = 0
        var albumsLoading = false
        var created: [PlaylistItem] = []
        var saved: [PlaylistItem] = []
        var albums: [AlbumItem] = []
        var bottomInset: CGFloat = 148
        var clipRight: CGFloat = 0
        var dark = false
        var accentHex = "#ec4b4d"
        var reduceMotion = false
        var reduceTransparency = false
        var highContrast = false
    }

    var onProfileTapped: (() -> Void)?
    var onLoginTapped: (() -> Void)?
    var onQuickAction: ((String) -> Void)? // "recent", "local", "cloud", "artists"
    var onLikedTapped: (() -> Void)?
    var onHeartModeTapped: (() -> Void)?
    var onRankTapped: (() -> Void)?
    var onSelectTab: ((Int) -> Void)?
    var onNewPlaylist: (() -> Void)?
    var onPlaylistTapped: ((Int64) -> Void)?
    var onPlaylistMore: ((Int64, CGRect) -> Void)?
    var onAlbumTapped: ((Int64) -> Void)?
    var onScrollMetricsChanged: ((_ offsetY: CGFloat, _ maxY: CGFloat) -> Void)?

    private let isPreview: Bool
    private var state = State()
    private var lastListSignature = ""
    private var lastLoadedAvatarURL = ""
    private var lastLoadedLikedURL = ""

    private let clipView = UIView()
    private let scrollView = LibraryScrollView()
    private let contentView = UIView()

    // Pull-to-stretch atmospheric hero backdrop behind scroll content
    private let heroBackdrop = LibraryGradientView()
    private let heroRadialGlow = LibraryRadialGlowView()

    // Hero section
    private let heroStack = UIView()
    private let avatarShadowWrap = UIView()
    private let avatarImageView = UIImageView()
    private let avatarFallbackIcon = UIImageView()
    private let nameButton = UIButton(type: .system)
    private let nameLabel = UILabel()
    private let levelBadge = UILabel()
    private let statsButton = UIButton(type: .system)
    private let statsLabel = UILabel()
    private let statsChevron = UIImageView()
    private let quickRow = UIStackView()
    private var quickButtons: [UIButton] = []

    // Rising rounded drawer
    private let drawerView = UIView()
    private let drawerTopBorder = UIView()

    // Signed-out prompt inside drawer
    private let signedOutCard = UIView()
    private let signedOutTitle = UILabel()
    private let signedOutSub = UILabel()
    private let signedOutBtn = UIButton(type: .system)

    // Core music card (Liked Songs + Listening Rank)
    private let coreCard = UIView()
    private let likedRowBtn = LibraryRowControl()
    private let likedCoverWrap = UIView()
    private let likedCoverImage = UIImageView()
    private let likedCoverScrim = UIView()
    private let likedCoverHeart = UIImageView()
    private let likedTitleLabel = UILabel()
    private let likedSubLabel = UILabel()
    private let heartModeBtn = UIButton(type: .system)
    private let coreDivider = UIView()
    private let rankRowBtn = LibraryRowControl()
    private let rankCoverWrap = UIView()
    private let rankBar1 = UIView()
    private let rankBar2 = UIView()
    private let rankBar3 = UIView()
    private let rankTitleLabel = UILabel()
    private let rankSubLabel = UILabel()
    private let rankChevron = UIImageView()

    // NetEase 3-tab underline bar + native iOS 26 UIGlassEffect '+' orb
    private let tabsBar = UIView()
    private let tabButtons: [UIButton] = [UIButton(type: .custom), UIButton(type: .custom), UIButton(type: .custom)]
    private let tabIndicator = UIView()
    private let plusGlass = UIVisualEffectView(effect: nil)
    private let plusBtn = UIButton(type: .system)

    // Collection list card (playlists or albums)
    private let listCard = UIView()
    private let listStack = UIStackView()
    private let emptyLabel = UILabel()
    private let footerLabel = UILabel()

    init(frame: CGRect = .zero, isPreview: Bool = false) {
        self.isPreview = isPreview
        super.init(frame: frame)
        isHidden = true
        backgroundColor = .clear

        clipView.backgroundColor = .clear
        clipView.clipsToBounds = true
        addSubview(clipView)

        scrollView.delegate = self
        scrollView.alwaysBounceVertical = true
        scrollView.showsVerticalScrollIndicator = true
        scrollView.showsHorizontalScrollIndicator = false
        scrollView.contentInsetAdjustmentBehavior = .never
        scrollView.delaysContentTouches = true
        scrollView.canCancelContentTouches = true
        clipView.addSubview(scrollView)

        heroBackdrop.isUserInteractionEnabled = false
        scrollView.addSubview(heroBackdrop)
        heroRadialGlow.isUserInteractionEnabled = false
        heroBackdrop.addSubview(heroRadialGlow)

        contentView.backgroundColor = .clear
        scrollView.addSubview(contentView)

        setupHero()
        setupDrawer()

        if isPreview {
            isUserInteractionEnabled = false
            scrollView.showsVerticalScrollIndicator = false
        }
    }

    required init?(coder: NSCoder) { fatalError() }

    private func setupHero() {
        heroStack.backgroundColor = .clear
        contentView.addSubview(heroStack)

        avatarShadowWrap.layer.shadowColor = UIColor.black.cgColor
        avatarShadowWrap.layer.shadowOpacity = 0.28
        avatarShadowWrap.layer.shadowRadius = 10
        avatarShadowWrap.layer.shadowOffset = CGSize(width: 0, height: 5)
        heroStack.addSubview(avatarShadowWrap)

        avatarImageView.contentMode = .scaleAspectFill
        avatarImageView.clipsToBounds = true
        avatarImageView.layer.cornerRadius = 32
        avatarImageView.layer.borderWidth = 1.5
        avatarImageView.layer.borderColor = UIColor.white.withAlphaComponent(0.28).cgColor
        avatarImageView.isUserInteractionEnabled = true
        avatarImageView.addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapProfile)))
        avatarShadowWrap.addSubview(avatarImageView)

        avatarFallbackIcon.image = UIImage(systemName: "person.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 26, weight: .medium))
        avatarFallbackIcon.contentMode = .center
        avatarFallbackIcon.isUserInteractionEnabled = false
        avatarImageView.addSubview(avatarFallbackIcon)

        nameButton.addTarget(self, action: #selector(tapProfile), for: .touchUpInside)
        heroStack.addSubview(nameButton)

        nameLabel.font = .systemFont(ofSize: 21, weight: .bold)
        nameLabel.textAlignment = .center
        nameLabel.lineBreakMode = .byTruncatingTail
        nameLabel.isUserInteractionEnabled = false
        nameButton.addSubview(nameLabel)

        levelBadge.font = .monospacedDigitSystemFont(ofSize: 11, weight: .semibold)
        levelBadge.textAlignment = .center
        levelBadge.layer.cornerRadius = 9.5
        levelBadge.layer.cornerCurve = .continuous
        levelBadge.clipsToBounds = true
        levelBadge.layer.borderWidth = 0.5
        levelBadge.isUserInteractionEnabled = false
        nameButton.addSubview(levelBadge)

        statsButton.addTarget(self, action: #selector(tapProfile), for: .touchUpInside)
        heroStack.addSubview(statsButton)

        statsLabel.font = .monospacedDigitSystemFont(ofSize: 12.5, weight: .regular)
        statsLabel.lineBreakMode = .byTruncatingTail
        statsLabel.isUserInteractionEnabled = false
        statsButton.addSubview(statsLabel)

        statsChevron.image = UIImage(systemName: "chevron.right", withConfiguration: UIImage.SymbolConfiguration(pointSize: 10.5, weight: .semibold))
        statsChevron.contentMode = .scaleAspectFit
        statsChevron.isUserInteractionEnabled = false
        statsButton.addSubview(statsChevron)

        quickRow.axis = .horizontal
        quickRow.distribution = .fillEqually
        quickRow.spacing = 7
        heroStack.addSubview(quickRow)

        let actions: [(id: String, title: String, accessLabel: String, symbol: String)] = [
            ("recent", "最近", "最近播放", "clock"),
            ("local", "本地", "本地音乐", "folder"),
            ("cloud", "网盘", "音乐云盘", "cloud"),
            ("artists", "歌手", "关注歌手", "person.2"),
        ]
        for (idx, act) in actions.enumerated() {
            let btn = UIButton(type: .system)
            var cfg = UIButton.Configuration.plain()
            cfg.image = UIImage(systemName: act.symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: 13.5, weight: .medium))
            cfg.imagePadding = 5
            cfg.contentInsets = NSDirectionalEdgeInsets(top: 0, leading: 6, bottom: 0, trailing: 6)
            cfg.titleLineBreakMode = .byClipping
            cfg.attributedTitle = AttributedString(act.title, attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 12.5, weight: .medium)]))
            btn.configuration = cfg
            btn.layer.cornerRadius = 18
            btn.layer.cornerCurve = .continuous
            btn.layer.borderWidth = 0.5
            btn.tag = idx
            btn.accessibilityLabel = act.accessLabel
            btn.addTarget(self, action: #selector(tapQuickAction(_:)), for: .touchUpInside)
            quickRow.addArrangedSubview(btn)
            quickButtons.append(btn)
        }
    }

    private func setupDrawer() {
        drawerView.layer.cornerRadius = 24
        drawerView.layer.cornerCurve = .continuous
        drawerView.layer.maskedCorners = [.layerMinXMinYCorner, .layerMaxXMinYCorner]
        contentView.addSubview(drawerView)

        drawerTopBorder.isUserInteractionEnabled = false
        drawerView.addSubview(drawerTopBorder)

        // Signed-out card
        signedOutCard.layer.cornerRadius = 16
        signedOutCard.layer.cornerCurve = .continuous
        signedOutCard.layer.borderWidth = 0.5
        signedOutCard.isHidden = true
        drawerView.addSubview(signedOutCard)

        signedOutTitle.text = "登录网易云音乐"
        signedOutTitle.font = .systemFont(ofSize: 16, weight: .semibold)
        signedOutTitle.textAlignment = .center
        signedOutCard.addSubview(signedOutTitle)

        signedOutSub.text = "登录后同步歌单、我喜欢的音乐、听歌排行与收藏专辑"
        signedOutSub.font = .systemFont(ofSize: 13, weight: .regular)
        signedOutSub.textAlignment = .center
        signedOutSub.numberOfLines = 0
        signedOutCard.addSubview(signedOutSub)

        signedOutBtn.setTitle("立即登录", for: .normal)
        signedOutBtn.titleLabel?.font = .systemFont(ofSize: 14.5, weight: .semibold)
        signedOutBtn.layer.cornerRadius = 18
        signedOutBtn.layer.cornerCurve = .continuous
        signedOutBtn.addTarget(self, action: #selector(tapLogin), for: .touchUpInside)
        signedOutCard.addSubview(signedOutBtn)

        // Core card: Liked Songs + Listening Rank
        coreCard.layer.cornerRadius = 16
        coreCard.layer.cornerCurve = .continuous
        coreCard.layer.borderWidth = 0.5
        coreCard.clipsToBounds = true
        drawerView.addSubview(coreCard)

        likedRowBtn.addTarget(self, action: #selector(tapLiked), for: .touchUpInside)
        likedRowBtn.accessibilityLabel = "我喜欢的音乐"
        coreCard.addSubview(likedRowBtn)

        likedCoverWrap.layer.cornerRadius = 10
        likedCoverWrap.layer.cornerCurve = .continuous
        likedCoverWrap.clipsToBounds = true
        likedCoverWrap.isUserInteractionEnabled = false
        likedRowBtn.addSubview(likedCoverWrap)

        likedCoverImage.contentMode = .scaleAspectFill
        likedCoverImage.clipsToBounds = true
        likedCoverWrap.addSubview(likedCoverImage)

        likedCoverScrim.backgroundColor = UIColor.black.withAlphaComponent(0.24)
        likedCoverWrap.addSubview(likedCoverScrim)

        likedCoverHeart.image = UIImage(systemName: "heart.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 20, weight: .semibold))
        likedCoverHeart.tintColor = UIColor.white.withAlphaComponent(0.94)
        likedCoverHeart.contentMode = .center
        likedCoverHeart.layer.shadowColor = UIColor.black.cgColor
        likedCoverHeart.layer.shadowOpacity = 0.45
        likedCoverHeart.layer.shadowRadius = 4
        likedCoverHeart.layer.shadowOffset = CGSize(width: 0, height: 1)
        likedCoverWrap.addSubview(likedCoverHeart)

        likedTitleLabel.text = "我喜欢的音乐"
        likedTitleLabel.font = .systemFont(ofSize: 15.5, weight: .semibold)
        likedTitleLabel.lineBreakMode = .byTruncatingTail
        likedTitleLabel.isUserInteractionEnabled = false
        likedRowBtn.addSubview(likedTitleLabel)

        likedSubLabel.font = .monospacedDigitSystemFont(ofSize: 12.5, weight: .regular)
        likedSubLabel.lineBreakMode = .byTruncatingTail
        likedSubLabel.isUserInteractionEnabled = false
        likedRowBtn.addSubview(likedSubLabel)

        var heartCfg = UIButton.Configuration.plain()
        heartCfg.image = UIImage(systemName: "heart.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: 11, weight: .semibold))
        heartCfg.imagePadding = 4
        heartCfg.contentInsets = NSDirectionalEdgeInsets(top: 0, leading: 10, bottom: 0, trailing: 10)
        heartCfg.titleLineBreakMode = .byClipping
        heartCfg.attributedTitle = AttributedString("心动模式", attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 12, weight: .semibold)]))
        heartModeBtn.configuration = heartCfg
        heartModeBtn.titleLabel?.numberOfLines = 1
        heartModeBtn.layer.cornerRadius = 14
        heartModeBtn.layer.cornerCurve = .continuous
        heartModeBtn.layer.borderWidth = 0.5
        heartModeBtn.accessibilityLabel = "心动模式"
        heartModeBtn.addTarget(self, action: #selector(tapHeartMode), for: .touchUpInside)
        likedRowBtn.addSubview(heartModeBtn)

        coreDivider.isUserInteractionEnabled = false
        coreCard.addSubview(coreDivider)

        rankRowBtn.addTarget(self, action: #selector(tapRank), for: .touchUpInside)
        rankRowBtn.accessibilityLabel = "听歌排行"
        coreCard.addSubview(rankRowBtn)

        rankCoverWrap.layer.cornerRadius = 10
        rankCoverWrap.layer.cornerCurve = .continuous
        rankCoverWrap.clipsToBounds = true
        rankCoverWrap.isUserInteractionEnabled = false
        rankRowBtn.addSubview(rankCoverWrap)

        for bar in [rankBar1, rankBar2, rankBar3] {
            bar.layer.cornerRadius = 2
            rankCoverWrap.addSubview(bar)
        }

        rankTitleLabel.text = "听歌排行"
        rankTitleLabel.font = .systemFont(ofSize: 15.5, weight: .semibold)
        rankTitleLabel.lineBreakMode = .byTruncatingTail
        rankTitleLabel.isUserInteractionEnabled = false
        rankRowBtn.addSubview(rankTitleLabel)

        rankSubLabel.font = .monospacedDigitSystemFont(ofSize: 12.5, weight: .regular)
        rankSubLabel.numberOfLines = 1
        rankSubLabel.lineBreakMode = .byTruncatingTail
        rankSubLabel.isUserInteractionEnabled = false
        rankRowBtn.addSubview(rankSubLabel)

        rankChevron.image = UIImage(systemName: "chevron.right", withConfiguration: UIImage.SymbolConfiguration(pointSize: 12.5, weight: .semibold))
        rankChevron.contentMode = .scaleAspectFit
        rankChevron.isUserInteractionEnabled = false
        rankRowBtn.addSubview(rankChevron)

        // NetEase 3-tab underline bar
        drawerView.addSubview(tabsBar)
        for (idx, btn) in tabButtons.enumerated() {
            btn.tag = idx
            btn.contentHorizontalAlignment = .left
            btn.addTarget(self, action: #selector(tapTab(_:)), for: .touchUpInside)
            tabsBar.addSubview(btn)
        }
        tabIndicator.layer.cornerRadius = 1.5
        tabIndicator.isUserInteractionEnabled = false
        tabsBar.addSubview(tabIndicator)

        plusBtn.setImage(UIImage(systemName: "plus", withConfiguration: UIImage.SymbolConfiguration(pointSize: 16, weight: .semibold)), for: .normal)
        plusBtn.accessibilityLabel = "新建歌单"
        plusBtn.addTarget(self, action: #selector(tapNewPlaylist), for: .touchUpInside)
        plusGlass.contentView.addSubview(plusBtn)
        tabsBar.addSubview(plusGlass)

        // List card
        listCard.layer.cornerRadius = 16
        listCard.layer.cornerCurve = .continuous
        listCard.layer.borderWidth = 0.5
        listCard.clipsToBounds = true
        drawerView.addSubview(listCard)

        listStack.axis = .vertical
        listStack.spacing = 0
        listCard.addSubview(listStack)

        emptyLabel.font = .systemFont(ofSize: 14, weight: .regular)
        emptyLabel.textAlignment = .center
        emptyLabel.isHidden = true
        listCard.addSubview(emptyLabel)

        footerLabel.font = .monospacedDigitSystemFont(ofSize: 12, weight: .regular)
        footerLabel.textAlignment = .center
        drawerView.addSubview(footerLabel)
    }

    func syncScrollOffset(from other: PhoneGlassLibraryOverlayView) {
        let target = other.scrollView.contentOffset
        if abs(scrollView.contentOffset.y - target.y) > 0.5 {
            scrollView.contentOffset = target
        }
    }

    func scrollToTop(animated: Bool) {
        scrollView.setContentOffset(.zero, animated: animated)
    }

    func currentScrollOffsetY() -> CGFloat {
        scrollView.contentOffset.y
    }

    func refreshForAccessibility() {
        LiquidGlassFactory.invalidateCache(for: plusGlass)
        lastListSignature = ""
        apply(state, immediate: true)
    }

    func apply(_ next: State, immediate: Bool = false) {
        let old = state
        let becameVisible = next.visible && !old.visible
        let tabChanged = next.tabsSelected != old.tabsSelected
        state = next

        isHidden = !next.visible
        if !next.visible {
            return
        }

        let dark = next.dark
        let accent = UIColor(hexString: next.accentHex)
        let pageBg = dark ? UIColor(red: 0.102, green: 0.102, blue: 0.125, alpha: 1) : UIColor.white
        let surfaceBg = dark ? UIColor(red: 0.137, green: 0.137, blue: 0.161, alpha: 1) : UIColor(red: 0.957, green: 0.957, blue: 0.965, alpha: 1)
        let textPrimary: UIColor = dark ? UIColor(red: 0.96, green: 0.96, blue: 0.97, alpha: 1) : UIColor(red: 0.114, green: 0.114, blue: 0.122, alpha: 1)
        let textSecondary: UIColor = dark ? UIColor(red: 0.92, green: 0.92, blue: 0.96, alpha: 0.60) : UIColor(red: 0.235, green: 0.235, blue: 0.263, alpha: 0.62)
        let textMuted: UIColor = dark ? UIColor(red: 0.92, green: 0.92, blue: 0.96, alpha: 0.34) : UIColor(red: 0.235, green: 0.235, blue: 0.263, alpha: 0.36)
        let sepColor: UIColor = dark ? UIColor.white.withAlphaComponent(0.07) : UIColor.black.withAlphaComponent(0.07)

        backgroundColor = pageBg
        scrollView.backgroundColor = pageBg
        scrollView.indicatorStyle = dark ? .white : .black

        // Atmospheric hero colors
        if dark {
            heroBackdrop.setColors([
                UIColor(red: 0.243, green: 0.192, blue: 0.176, alpha: 1),
                UIColor(red: 0.165, green: 0.137, blue: 0.149, alpha: 1),
                pageBg,
            ])
            heroRadialGlow.tint = UIColor(red: 0.84, green: 0.65, blue: 0.53, alpha: 0.16)
        } else {
            heroBackdrop.setColors([
                UIColor(red: 0.918, green: 0.886, blue: 0.863, alpha: 1),
                UIColor(red: 0.961, green: 0.949, blue: 0.941, alpha: 1),
                pageBg,
            ])
            heroRadialGlow.tint = UIColor(red: 0.86, green: 0.58, blue: 0.45, alpha: 0.12)
        }

        // Profile hero
        let nick = next.signedIn && !next.nickname.isEmpty ? next.nickname : "立即登录"
        nameLabel.text = nick
        nameLabel.textColor = textPrimary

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
            var parts: [String] = []
            if next.follows > 0 || next.followers > 0 {
                parts.append("\(formatCount(next.follows)) 关注")
                parts.append("\(formatCount(next.followers)) 粉丝")
            }
            if next.listenSongs > 0 {
                parts.append("累计听歌 \(formatCount(next.listenSongs)) 首")
            }
            statsLabel.text = parts.isEmpty ? "查看个人主页" : parts.joined(separator: " · ")
        } else {
            statsLabel.text = "登录后同步歌单、喜欢与听歌排行"
        }
        statsLabel.textColor = textSecondary
        statsChevron.tintColor = textMuted

        // Avatar
        avatarImageView.backgroundColor = dark ? UIColor.white.withAlphaComponent(0.08) : UIColor.black.withAlphaComponent(0.06)
        avatarFallbackIcon.tintColor = textSecondary
        if next.signedIn && !next.avatarURL.isEmpty {
            if lastLoadedAvatarURL != next.avatarURL {
                lastLoadedAvatarURL = next.avatarURL
                let urlStr = next.avatarURL
                ChromeArtworkCache.shared.load(urlString: urlStr, coverKey: "") { [weak self] img in
                    guard let self, self.state.avatarURL == urlStr else { return }
                    self.avatarImageView.image = img
                    self.avatarFallbackIcon.isHidden = img != nil
                }
            }
        } else {
            lastLoadedAvatarURL = ""
            avatarImageView.image = nil
            avatarFallbackIcon.isHidden = false
        }

        // Quick 4 chips
        let chipBg = dark ? UIColor.white.withAlphaComponent(0.08) : UIColor.black.withAlphaComponent(0.045)
        let chipRim = dark ? UIColor.white.withAlphaComponent(0.11) : UIColor.black.withAlphaComponent(0.07)
        for btn in quickButtons {
            btn.backgroundColor = chipBg
            btn.layer.borderColor = chipRim.cgColor
            if var cfg = btn.configuration {
                cfg.baseForegroundColor = textPrimary
                btn.configuration = cfg
            }
        }

        // Drawer surface
        drawerView.backgroundColor = pageBg
        drawerTopBorder.backgroundColor = dark ? UIColor.white.withAlphaComponent(0.09) : UIColor.black.withAlphaComponent(0.06)

        // Signed-out vs signed-in
        signedOutCard.isHidden = next.signedIn
        coreCard.isHidden = !next.signedIn
        tabsBar.isHidden = !next.signedIn
        listCard.isHidden = !next.signedIn
        footerLabel.isHidden = !next.signedIn

        if !next.signedIn {
            signedOutCard.backgroundColor = surfaceBg
            signedOutCard.layer.borderColor = sepColor.cgColor
            signedOutTitle.textColor = textPrimary
            signedOutSub.textColor = textSecondary
            signedOutBtn.backgroundColor = accent
            signedOutBtn.setTitleColor(.white, for: .normal)
        } else {
            // Core card
            coreCard.backgroundColor = surfaceBg
            coreCard.layer.borderColor = sepColor.cgColor
            coreDivider.backgroundColor = sepColor
            let highlightColor = dark ? UIColor.white.withAlphaComponent(0.06) : UIColor.black.withAlphaComponent(0.05)
            likedRowBtn.pressColor = highlightColor
            rankRowBtn.pressColor = highlightColor

            // Liked songs song-cover
            likedCoverWrap.backgroundColor = UIColor(red: 0.72, green: 0.24, blue: 0.27, alpha: 1)
            if !next.likedCoverURL.isEmpty {
                if lastLoadedLikedURL != next.likedCoverURL {
                    lastLoadedLikedURL = next.likedCoverURL
                    let urlStr = next.likedCoverURL
                    ChromeArtworkCache.shared.load(urlString: urlStr, coverKey: "") { [weak self] img in
                        guard let self, self.state.likedCoverURL == urlStr else { return }
                        self.likedCoverImage.image = img
                        self.likedCoverScrim.isHidden = img == nil
                    }
                }
            } else {
                lastLoadedLikedURL = ""
                likedCoverImage.image = nil
                likedCoverScrim.isHidden = true
            }
            likedTitleLabel.textColor = textPrimary
            likedSubLabel.text = "\(next.likedCount) 首"
            likedSubLabel.textColor = textSecondary

            heartModeBtn.backgroundColor = next.heartModeActive ? accent : accent.withAlphaComponent(dark ? 0.16 : 0.12)
            heartModeBtn.layer.borderColor = accent.withAlphaComponent(0.28).cgColor
            if var hcfg = heartModeBtn.configuration {
                hcfg.baseForegroundColor = next.heartModeActive ? .white : accent
                hcfg.titleLineBreakMode = .byClipping
                hcfg.attributedTitle = AttributedString(
                    next.heartModeActive ? "心动中" : "心动模式",
                    attributes: AttributeContainer([.font: UIFont.systemFont(ofSize: 12, weight: .semibold)])
                )
                heartModeBtn.configuration = hcfg
            }

            // Rank row (strictly single-line subtitle)
            rankCoverWrap.backgroundColor = dark
                ? UIColor(red: 0.20, green: 0.16, blue: 0.19, alpha: 1)
                : accent.withAlphaComponent(0.11)
            rankBar1.backgroundColor = accent.withAlphaComponent(0.62)
            rankBar2.backgroundColor = accent
            rankBar3.backgroundColor = accent.withAlphaComponent(0.78)
            rankTitleLabel.textColor = textPrimary
            rankSubLabel.text = next.listenSongs > 0
                ? "累计听歌 \(formatCount(next.listenSongs)) 首"
                : "查看最近一周与所有时间"
            rankSubLabel.textColor = textSecondary
            rankChevron.tintColor = textMuted

            // NetEase 3-tab underline bar
            let tabDefs: [(String, Int)] = [
                ("创建歌单", next.createdCount),
                ("收藏歌单", next.savedCount),
                ("收藏专辑", next.albumsCount),
            ]
            for (i, (label, cnt)) in tabDefs.enumerated() {
                let selected = i == next.tabsSelected
                let attr = NSMutableAttributedString(
                    string: label,
                    attributes: [
                        .font: UIFont.systemFont(ofSize: selected ? 15.5 : 14.5, weight: selected ? .bold : .medium),
                        .foregroundColor: selected ? textPrimary : textSecondary,
                    ]
                )
                if cnt > 0 {
                    attr.append(NSAttributedString(
                        string: " \(cnt)",
                        attributes: [
                            .font: UIFont.monospacedDigitSystemFont(ofSize: 11.5, weight: .medium),
                            .foregroundColor: selected ? textSecondary : textMuted,
                        ]
                    ))
                }
                tabButtons[i].setAttributedTitle(attr, for: .normal)
                tabButtons[i].accessibilityLabel = cnt > 0 ? "\(label) \(cnt)" : label
                tabButtons[i].accessibilityTraits = selected ? [.button, .selected] : [.button]
            }
            tabIndicator.backgroundColor = accent

            // Native iOS 26 UIGlassEffect '+' orb (hidden on 收藏专辑)
            let showPlus = next.tabsSelected != 2
            plusGlass.isHidden = !showPlus
            plusGlass.overrideUserInterfaceStyle = dark ? .dark : .light
            plusBtn.tintColor = textPrimary
            LiquidGlassFactory.applyGlass(
                to: plusGlass,
                clear: false,
                interactive: true,
                dark: dark,
                cornerRadius: 18,
                reduceTransparency: next.reduceTransparency,
                highContrast: next.highContrast
            )

            // List card appearance
            listCard.backgroundColor = surfaceBg
            listCard.layer.borderColor = sepColor.cgColor
            emptyLabel.textColor = textSecondary
            footerLabel.textColor = textMuted

            rebuildListIfNeeded(next: next, dark: dark, textPrimary: textPrimary, textSecondary: textSecondary, textMuted: textMuted, sepColor: sepColor)
        }

        setNeedsLayout()
        if becameVisible || immediate {
            layoutIfNeeded()
        } else if tabChanged {
            layoutTabButtons()
            if !next.reduceMotion {
                UIView.animate(withDuration: 0.24, delay: 0, usingSpringWithDamping: 0.88, initialSpringVelocity: 0.4, options: [.allowUserInteraction, .beginFromCurrentState]) {
                    self.layoutTabIndicator()
                }
            } else {
                layoutTabIndicator()
            }
        }
    }

    private func rebuildListIfNeeded(
        next: State,
        dark: Bool,
        textPrimary: UIColor,
        textSecondary: UIColor,
        textMuted: UIColor,
        sepColor: UIColor
    ) {
        let sig: String
        switch next.tabsSelected {
        case 1:
            sig = "saved:\(dark):\(next.saved.map { "\($0.id):\($0.name):\($0.trackCount):\($0.coverURL):\($0.creator)" }.joined(separator: "|"))"
        case 2:
            sig = "albums:\(dark):\(next.albumsLoading):\(next.albums.map { "\($0.id):\($0.name):\($0.artist):\($0.trackCount):\($0.year):\($0.coverURL)" }.joined(separator: "|"))"
        default:
            sig = "created:\(dark):\(next.created.map { "\($0.id):\($0.name):\($0.trackCount):\($0.coverURL)" }.joined(separator: "|"))"
        }
        guard sig != lastListSignature else { return }
        lastListSignature = sig

        for v in listStack.arrangedSubviews {
            listStack.removeArrangedSubview(v)
            v.removeFromSuperview()
        }

        let pressColor = dark ? UIColor.white.withAlphaComponent(0.06) : UIColor.black.withAlphaComponent(0.05)

        if next.tabsSelected == 2 {
            // Collected Albums
            if next.albums.isEmpty {
                emptyLabel.text = next.albumsLoading ? "正在加载收藏专辑…" : "还没有收藏专辑"
                emptyLabel.isHidden = false
                footerLabel.text = ""
                return
            }
            emptyLabel.isHidden = true
            footerLabel.text = "共 \(next.albums.count) 张收藏专辑"
            for (idx, al) in next.albums.enumerated() {
                let row = LibraryAlbumRowView(
                    item: al,
                    showSeparator: idx > 0,
                    dark: dark,
                    textPrimary: textPrimary,
                    textSecondary: textSecondary,
                    sepColor: sepColor,
                    pressColor: pressColor
                )
                row.onTap = { [weak self] in
                    ChromeHaptics.shared.light()
                    self?.onAlbumTapped?(al.id)
                }
                listStack.addArrangedSubview(row)
            }
            return
        }

        let playlists = next.tabsSelected == 1 ? next.saved : next.created
        if playlists.isEmpty {
            emptyLabel.text = next.tabsSelected == 1 ? "还没有收藏歌单" : "还没有创建歌单"
            emptyLabel.isHidden = false
            footerLabel.text = ""
            return
        }
        emptyLabel.isHidden = true
        footerLabel.text = next.tabsSelected == 1 ? "共 \(playlists.count) 个收藏歌单" : "共 \(playlists.count) 个自建歌单"

        for (idx, pl) in playlists.enumerated() {
            let row = LibraryPlaylistRowView(
                item: pl,
                showSeparator: idx > 0,
                dark: dark,
                textPrimary: textPrimary,
                textSecondary: textSecondary,
                textMuted: textMuted,
                sepColor: sepColor,
                pressColor: pressColor
            )
            row.onTap = { [weak self] in
                ChromeHaptics.shared.light()
                self?.onPlaylistTapped?(pl.id)
            }
            row.onMore = { [weak self] sourceBtn in
                guard let self else { return }
                ChromeHaptics.shared.light()
                let anchor = sourceBtn.convert(sourceBtn.bounds, to: self.window)
                self.onPlaylistMore?(pl.id, anchor)
            }
            listStack.addArrangedSubview(row)
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        guard !isHidden, bounds.width > 0, bounds.height > 0 else { return }
        let safe = window?.safeAreaInsets ?? safeAreaInsets
        let topSafe = max(safe.top, 20)
        let pad: CGFloat = 16
        let w = bounds.width
        let contentW = w - pad * 2

        let clipW = state.clipRight > 0 ? min(w, state.clipRight) : w
        clipView.frame = CGRect(x: 0, y: 0, width: clipW, height: bounds.height)
        scrollView.frame = bounds

        // Hero layout
        let heroTop = topSafe + 10
        let avatarSize: CGFloat = 64
        avatarShadowWrap.frame = CGRect(x: (w - avatarSize) * 0.5, y: heroTop, width: avatarSize, height: avatarSize)
        avatarImageView.frame = avatarShadowWrap.bounds
        avatarFallbackIcon.frame = avatarImageView.bounds

        // Name + Lv badge centered
        let nameSize = nameLabel.sizeThatFits(CGSize(width: contentW - 60, height: 28))
        let lvW: CGFloat = levelBadge.isHidden ? 0 : (levelBadge.sizeThatFits(CGSize(width: 60, height: 19)).width + 14)
        let lvGap: CGFloat = levelBadge.isHidden ? 0 : 6
        let nameRowW = min(contentW, ceil(nameSize.width) + lvGap + lvW)
        let nameRowY = avatarShadowWrap.frame.maxY + 9
        nameButton.frame = CGRect(x: (w - nameRowW) * 0.5, y: nameRowY, width: nameRowW, height: 26)
        nameLabel.frame = CGRect(x: 0, y: 0, width: nameRowW - lvGap - lvW, height: 26)
        if !levelBadge.isHidden {
            levelBadge.frame = CGRect(x: nameLabel.frame.maxX + lvGap, y: 3.5, width: lvW, height: 19)
        }

        // Stats row centered
        let statsFit = statsLabel.sizeThatFits(CGSize(width: contentW - 20, height: 20))
        let chevW: CGFloat = 11
        let statsW = min(contentW, ceil(statsFit.width) + 4 + chevW)
        let statsY = nameButton.frame.maxY + 4
        statsButton.frame = CGRect(x: (w - statsW) * 0.5, y: statsY, width: statsW, height: 20)
        statsLabel.frame = CGRect(x: 0, y: 0, width: statsW - 4 - chevW, height: 20)
        statsChevron.frame = CGRect(x: statsLabel.frame.maxX + 4, y: 4, width: chevW, height: 12)

        // 4 quick pills
        let quickY = statsButton.frame.maxY + 14
        quickRow.frame = CGRect(x: pad, y: quickY, width: contentW, height: 36)

        let heroHeight = quickRow.frame.maxY + 18
        heroStack.frame = CGRect(x: 0, y: 0, width: w, height: heroHeight)

        // Drawer below hero
        var dy: CGFloat = 14
        if !state.signedIn {
            let cardH: CGFloat = 148
            signedOutCard.frame = CGRect(x: pad, y: dy, width: contentW, height: cardH)
            signedOutTitle.frame = CGRect(x: 16, y: 20, width: contentW - 32, height: 22)
            signedOutSub.frame = CGRect(x: 16, y: 48, width: contentW - 32, height: 36)
            signedOutBtn.frame = CGRect(x: (contentW - 140) * 0.5, y: 96, width: 140, height: 36)
            dy += cardH + 20
        } else {
            // Core card (Liked + Rank)
            let rowH: CGFloat = 68
            coreCard.frame = CGRect(x: pad, y: dy, width: contentW, height: rowH * 2)

            // Liked row
            likedRowBtn.frame = CGRect(x: 0, y: 0, width: contentW, height: rowH)
            likedCoverWrap.frame = CGRect(x: 12, y: 10, width: 48, height: 48)
            likedCoverImage.frame = likedCoverWrap.bounds
            likedCoverScrim.frame = likedCoverWrap.bounds
            likedCoverHeart.frame = likedCoverWrap.bounds

            let heartH: CGFloat = 28
            let heartW = max(78, min(116, ceil(heartModeBtn.sizeThatFits(CGSize(width: 140, height: heartH)).width) + 2))
            heartModeBtn.frame = CGRect(x: contentW - 12 - heartW, y: (rowH - heartH) * 0.5, width: heartW, height: heartH)
            let textX: CGFloat = 72
            let likedTextW = max(80, heartModeBtn.frame.minX - 10 - textX)
            likedTitleLabel.frame = CGRect(x: textX, y: 15, width: likedTextW, height: 20)
            likedSubLabel.frame = CGRect(x: textX, y: 37, width: likedTextW, height: 17)

            coreDivider.frame = CGRect(x: textX, y: rowH, width: contentW - textX - 12, height: 0.5)

            // Rank row
            rankRowBtn.frame = CGRect(x: 0, y: rowH, width: contentW, height: rowH)
            rankCoverWrap.frame = CGRect(x: 12, y: 10, width: 48, height: 48)
            rankBar1.frame = CGRect(x: 14, y: 22, width: 4.5, height: 14)
            rankBar2.frame = CGRect(x: 21.75, y: 12, width: 4.5, height: 24)
            rankBar3.frame = CGRect(x: 29.5, y: 18, width: 4.5, height: 18)
            rankChevron.frame = CGRect(x: contentW - 24, y: (rowH - 14) * 0.5, width: 12, height: 14)
            let rankTextW = max(80, rankChevron.frame.minX - 8 - textX)
            rankTitleLabel.frame = CGRect(x: textX, y: 15, width: rankTextW, height: 20)
            rankSubLabel.frame = CGRect(x: textX, y: 37, width: rankTextW, height: 17)

            dy += rowH * 2 + 12

            // Tabs bar
            let tabsH: CGFloat = 40
            tabsBar.frame = CGRect(x: pad, y: dy, width: contentW, height: tabsH)
            let orb: CGFloat = 36
            plusGlass.frame = CGRect(x: contentW - orb, y: (tabsH - orb) * 0.5, width: orb, height: orb)
            plusBtn.frame = plusGlass.contentView.bounds

            layoutTabButtons()
            layoutTabIndicator()
            dy += tabsH + 8

            // List card
            let rowCount = listStack.arrangedSubviews.count
            let listH: CGFloat = rowCount > 0 ? CGFloat(rowCount) * 66 : 96
            listCard.frame = CGRect(x: pad, y: dy, width: contentW, height: listH)
            listStack.frame = listCard.bounds
            emptyLabel.frame = listCard.bounds
            dy += listH + 14

            footerLabel.frame = CGRect(x: pad, y: dy, width: contentW, height: 18)
            dy += 22
        }

        let bottomClear = max(state.bottomInset, safe.bottom + 128)
        let drawerMinH = max(dy + bottomClear, bounds.height - heroHeight + 40)
        drawerView.frame = CGRect(x: 0, y: heroHeight, width: w, height: drawerMinH)
        drawerTopBorder.frame = CGRect(x: 0, y: 0, width: w, height: 0.5)

        let totalH = max(bounds.height + 1, heroHeight + dy + bottomClear)
        contentView.frame = CGRect(x: 0, y: 0, width: w, height: totalH)
        scrollView.contentSize = CGSize(width: w, height: totalH)
        scrollView.verticalScrollIndicatorInsets = UIEdgeInsets(top: topSafe + 44, left: 0, bottom: max(safe.bottom + 76, 90), right: 0)

        updateHeroStretch()
    }

    private func layoutTabButtons() {
        let tabsH = tabsBar.bounds.height > 0 ? tabsBar.bounds.height : 40
        var tx: CGFloat = 2
        let tabGap: CGFloat = 16
        for btn in tabButtons {
            let fit = btn.sizeThatFits(CGSize(width: 140, height: tabsH))
            let bw = ceil(fit.width) + 2
            btn.frame = CGRect(x: tx, y: 0, width: bw, height: tabsH - 6)
            tx += bw + tabGap
        }
    }

    private func layoutTabIndicator() {
        let labels = ["创建歌单", "收藏歌单", "收藏专辑"]
        let idx = max(0, min(tabButtons.count - 1, state.tabsSelected))
        let btn = tabButtons[idx]
        let labelW = (labels[idx] as NSString).size(withAttributes: [.font: UIFont.systemFont(ofSize: 15.5, weight: .bold)]).width
        let centerX = btn.frame.minX + min(btn.frame.width, labelW) * 0.5
        let indW: CGFloat = 20
        tabIndicator.frame = CGRect(x: centerX - indW * 0.5, y: tabsBar.bounds.height - 5, width: indW, height: 3)
    }

    private func updateHeroStretch() {
        let offsetY = scrollView.contentOffset.y
        let baseH = heroStack.frame.height + 36
        if offsetY < 0 {
            heroBackdrop.frame = CGRect(x: 0, y: offsetY, width: bounds.width, height: baseH - offsetY)
        } else {
            heroBackdrop.frame = CGRect(x: 0, y: 0, width: bounds.width, height: baseH)
        }
        heroRadialGlow.frame = heroBackdrop.bounds
    }

    func scrollViewDidScroll(_ scrollView: UIScrollView) {
        updateHeroStretch()
        guard !isPreview else { return }
        let maxY = max(0, scrollView.contentSize.height - scrollView.bounds.height)
        onScrollMetricsChanged?(scrollView.contentOffset.y, maxY)
    }

    private func formatCount(_ n: Int) -> String {
        if n >= 10000 {
            return String(format: "%.1f万", Double(n) / 10000.0)
        }
        let fmt = NumberFormatter()
        fmt.numberStyle = .decimal
        return fmt.string(from: NSNumber(value: n)) ?? "\(n)"
    }

    @objc private func tapProfile() {
        ChromeHaptics.shared.light()
        if state.signedIn {
            onProfileTapped?()
        } else {
            onLoginTapped?()
        }
    }

    @objc private func tapLogin() {
        ChromeHaptics.shared.light()
        onLoginTapped?()
    }

    @objc private func tapQuickAction(_ sender: UIButton) {
        ChromeHaptics.shared.light()
        let ids = ["recent", "local", "cloud", "artists"]
        guard sender.tag >= 0, sender.tag < ids.count else { return }
        onQuickAction?(ids[sender.tag])
    }

    @objc private func tapLiked() {
        ChromeHaptics.shared.light()
        onLikedTapped?()
    }

    @objc private func tapHeartMode() {
        ChromeHaptics.shared.light()
        onHeartModeTapped?()
    }

    @objc private func tapRank() {
        ChromeHaptics.shared.light()
        onRankTapped?()
    }

    @objc private func tapTab(_ sender: UIButton) {
        guard sender.tag != state.tabsSelected else { return }
        ChromeHaptics.shared.selection()
        var optimistic = state
        optimistic.tabsSelected = sender.tag
        apply(optimistic, immediate: false)
        onSelectTab?(sender.tag)
    }

    @objc private func tapNewPlaylist() {
        ChromeHaptics.shared.light()
        onNewPlaylist?()
    }
}

private final class LibraryScrollView: UIScrollView {
    override func touchesShouldCancel(in view: UIView) -> Bool {
        true
    }
}

private final class LibraryRowControl: UIControl {
    var pressColor: UIColor = UIColor.white.withAlphaComponent(0.06)
    override var isHighlighted: Bool {
        didSet {
            backgroundColor = isHighlighted ? pressColor : .clear
        }
    }
}

private final class LibraryPlaylistRowView: UIControl {
    var onTap: (() -> Void)?
    var onMore: ((UIButton) -> Void)?

    private let pressColor: UIColor
    private let coverView = UIImageView()
    private let titleLabel = UILabel()
    private let subLabel = UILabel()
    private let moreBtn = UIButton(type: .system)
    private let sep = UIView()
    private let coverURL: String

    init(
        item: PhoneGlassLibraryOverlayView.PlaylistItem,
        showSeparator: Bool,
        dark: Bool,
        textPrimary: UIColor,
        textSecondary: UIColor,
        textMuted: UIColor,
        sepColor: UIColor,
        pressColor: UIColor
    ) {
        self.pressColor = pressColor
        self.coverURL = item.coverURL
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        heightAnchor.constraint(equalToConstant: 66).isActive = true
        accessibilityLabel = item.name
        addTarget(self, action: #selector(handleTap), for: .touchUpInside)

        coverView.contentMode = .scaleAspectFill
        coverView.clipsToBounds = true
        coverView.layer.cornerRadius = 9
        coverView.layer.cornerCurve = .continuous
        coverView.backgroundColor = dark ? UIColor.white.withAlphaComponent(0.08) : UIColor.black.withAlphaComponent(0.06)
        coverView.layer.borderWidth = 0.5
        coverView.layer.borderColor = UIColor.white.withAlphaComponent(0.10).cgColor
        coverView.isUserInteractionEnabled = false
        addSubview(coverView)

        titleLabel.text = item.name
        titleLabel.font = .systemFont(ofSize: 15.5, weight: .medium)
        titleLabel.textColor = textPrimary
        titleLabel.lineBreakMode = .byTruncatingTail
        titleLabel.isUserInteractionEnabled = false
        addSubview(titleLabel)

        if item.saved && !item.creator.isEmpty {
            subLabel.text = "\(item.trackCount) 首 · \(item.creator)"
        } else {
            subLabel.text = "\(item.trackCount) 首"
        }
        subLabel.font = .monospacedDigitSystemFont(ofSize: 12.5, weight: .regular)
        subLabel.textColor = textSecondary
        subLabel.lineBreakMode = .byTruncatingTail
        subLabel.isUserInteractionEnabled = false
        addSubview(subLabel)

        moreBtn.setImage(UIImage(systemName: "ellipsis", withConfiguration: UIImage.SymbolConfiguration(pointSize: 15, weight: .medium)), for: .normal)
        moreBtn.tintColor = textMuted
        moreBtn.accessibilityLabel = "歌单操作：\(item.name)"
        moreBtn.addTarget(self, action: #selector(handleMore), for: .touchUpInside)
        addSubview(moreBtn)

        sep.backgroundColor = sepColor
        sep.isHidden = !showSeparator
        sep.isUserInteractionEnabled = false
        addSubview(sep)

        if !item.coverURL.isEmpty {
            ChromeArtworkCache.shared.load(urlString: item.coverURL, coverKey: "") { [weak self] img in
                guard let self, self.coverURL == item.coverURL else { return }
                self.coverView.image = img
            }
        }
    }

    required init?(coder: NSCoder) { fatalError() }

    override var isHighlighted: Bool {
        didSet { backgroundColor = isHighlighted ? pressColor : .clear }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width
        let h = bounds.height
        coverView.frame = CGRect(x: 12, y: (h - 46) * 0.5, width: 46, height: 46)
        moreBtn.frame = CGRect(x: w - 42, y: (h - 38) * 0.5, width: 38, height: 38)
        let tx: CGFloat = 70
        let tw = max(80, moreBtn.frame.minX - 6 - tx)
        titleLabel.frame = CGRect(x: tx, y: 14, width: tw, height: 20)
        subLabel.frame = CGRect(x: tx, y: 36, width: tw, height: 17)
        sep.frame = CGRect(x: tx, y: 0, width: w - tx, height: 0.5)
    }

    @objc private func handleTap() { onTap?() }
    @objc private func handleMore() { onMore?(moreBtn) }
}

private final class LibraryAlbumRowView: UIControl {
    var onTap: (() -> Void)?

    private let pressColor: UIColor
    private let vinylDisc = UIView()
    private let vinylHole = UIView()
    private let coverView = UIImageView()
    private let titleLabel = UILabel()
    private let subLabel = UILabel()
    private let chevron = UIImageView()
    private let sep = UIView()
    private let coverURL: String

    init(
        item: PhoneGlassLibraryOverlayView.AlbumItem,
        showSeparator: Bool,
        dark: Bool,
        textPrimary: UIColor,
        textSecondary: UIColor,
        sepColor: UIColor,
        pressColor: UIColor
    ) {
        self.pressColor = pressColor
        self.coverURL = item.coverURL
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        heightAnchor.constraint(equalToConstant: 66).isActive = true
        accessibilityLabel = item.name
        addTarget(self, action: #selector(handleTap), for: .touchUpInside)

        // NetEase peeking vinyl disc behind the square album sleeve
        vinylDisc.backgroundColor = UIColor(red: 0.08, green: 0.08, blue: 0.10, alpha: 1)
        vinylDisc.layer.cornerRadius = 20
        vinylDisc.layer.borderWidth = 0.5
        vinylDisc.layer.borderColor = UIColor.white.withAlphaComponent(0.14).cgColor
        vinylDisc.isUserInteractionEnabled = false
        addSubview(vinylDisc)

        vinylHole.backgroundColor = UIColor(red: 0.22, green: 0.22, blue: 0.26, alpha: 1)
        vinylHole.layer.cornerRadius = 5
        vinylHole.isUserInteractionEnabled = false
        vinylDisc.addSubview(vinylHole)

        coverView.contentMode = .scaleAspectFill
        coverView.clipsToBounds = true
        coverView.layer.cornerRadius = 8
        coverView.layer.cornerCurve = .continuous
        coverView.backgroundColor = dark ? UIColor.white.withAlphaComponent(0.08) : UIColor.black.withAlphaComponent(0.06)
        coverView.layer.borderWidth = 0.5
        coverView.layer.borderColor = UIColor.white.withAlphaComponent(0.12).cgColor
        coverView.isUserInteractionEnabled = false
        addSubview(coverView)

        titleLabel.text = item.name
        titleLabel.font = .systemFont(ofSize: 15.5, weight: .medium)
        titleLabel.textColor = textPrimary
        titleLabel.lineBreakMode = .byTruncatingTail
        titleLabel.isUserInteractionEnabled = false
        addSubview(titleLabel)

        var parts: [String] = []
        if !item.artist.isEmpty { parts.append(item.artist) }
        if item.trackCount > 0 { parts.append("\(item.trackCount) 首") }
        if !item.year.isEmpty { parts.append(item.year) }
        subLabel.text = parts.joined(separator: " · ")
        subLabel.font = .monospacedDigitSystemFont(ofSize: 12.5, weight: .regular)
        subLabel.textColor = textSecondary
        subLabel.lineBreakMode = .byTruncatingTail
        subLabel.isUserInteractionEnabled = false
        addSubview(subLabel)

        chevron.image = UIImage(systemName: "chevron.right", withConfiguration: UIImage.SymbolConfiguration(pointSize: 12, weight: .semibold))
        chevron.tintColor = textSecondary.withAlphaComponent(0.6)
        chevron.contentMode = .scaleAspectFit
        chevron.isUserInteractionEnabled = false
        addSubview(chevron)

        sep.backgroundColor = sepColor
        sep.isHidden = !showSeparator
        sep.isUserInteractionEnabled = false
        addSubview(sep)

        if !item.coverURL.isEmpty {
            ChromeArtworkCache.shared.load(urlString: item.coverURL, coverKey: "") { [weak self] img in
                guard let self, self.coverURL == item.coverURL else { return }
                self.coverView.image = img
            }
        }
    }

    required init?(coder: NSCoder) { fatalError() }

    override var isHighlighted: Bool {
        didSet { backgroundColor = isHighlighted ? pressColor : .clear }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        let w = bounds.width
        let h = bounds.height
        coverView.frame = CGRect(x: 12, y: (h - 46) * 0.5, width: 46, height: 46)
        vinylDisc.frame = CGRect(x: 26, y: (h - 40) * 0.5, width: 40, height: 40)
        vinylHole.frame = CGRect(x: 15, y: 15, width: 10, height: 10)
        chevron.frame = CGRect(x: w - 24, y: (h - 14) * 0.5, width: 12, height: 14)
        let tx: CGFloat = 78
        let tw = max(80, chevron.frame.minX - 8 - tx)
        titleLabel.frame = CGRect(x: tx, y: 14, width: tw, height: 20)
        subLabel.frame = CGRect(x: tx, y: 36, width: tw, height: 17)
        sep.frame = CGRect(x: tx, y: 0, width: w - tx, height: 0.5)
    }

    @objc private func handleTap() { onTap?() }
}

private final class LibraryGradientView: UIView {
    override class var layerClass: AnyClass { CAGradientLayer.self }
    var gradientLayer: CAGradientLayer { layer as! CAGradientLayer }

    override init(frame: CGRect) {
        super.init(frame: frame)
        gradientLayer.startPoint = CGPoint(x: 0.5, y: 0)
        gradientLayer.endPoint = CGPoint(x: 0.5, y: 1)
        gradientLayer.locations = [0, 0.58, 1]
    }

    required init?(coder: NSCoder) { fatalError() }

    func setColors(_ colors: [UIColor]) {
        gradientLayer.colors = colors.map(\.cgColor)
    }
}

private final class LibraryRadialGlowView: UIView {
    var tint: UIColor = UIColor(red: 0.84, green: 0.65, blue: 0.53, alpha: 0.16) {
        didSet { setNeedsDisplay() }
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        isOpaque = false
    }

    required init?(coder: NSCoder) { fatalError() }

    override func draw(_ rect: CGRect) {
        guard let ctx = UIGraphicsGetCurrentContext() else { return }
        let colors = [tint.cgColor, tint.withAlphaComponent(0).cgColor] as CFArray
        guard let grad = CGGradient(colorsSpace: CGColorSpaceCreateDeviceRGB(), colors: colors, locations: [0, 1]) else { return }
        let center = CGPoint(x: rect.midX, y: rect.height * 0.24)
        let radius = max(rect.width * 0.72, rect.height * 0.55)
        ctx.drawRadialGradient(grad, startCenter: center, startRadius: 0, endCenter: center, endRadius: radius, options: [])
    }
}
