import UIKit

/// Parsed representation of Go's `phonechrome.MenuSpec` / `MenuItem`.
struct NativeMenuSpec: Equatable {
    struct Item: Equatable {
        var id: String = ""
        var title: String = ""
        var subtitle: String = ""
        var symbol: String = ""
        var checked: Bool = false
        var disabled: Bool = false
        var destructive: Bool = false
        var inline: Bool = false
        var children: [Item] = []

        static func parse(_ dict: [String: Any]) -> Item {
            let rawChildren = dict["children"] as? [[String: Any]] ?? []
            return Item(
                id: dict["id"] as? String ?? "",
                title: dict["title"] as? String ?? "",
                subtitle: dict["subtitle"] as? String ?? "",
                symbol: dict["symbol"] as? String ?? "",
                checked: dict["checked"] as? Bool ?? false,
                disabled: dict["disabled"] as? Bool ?? false,
                destructive: dict["destructive"] as? Bool ?? false,
                inline: dict["inline"] as? Bool ?? false,
                children: rawChildren.map { Item.parse($0) }
            )
        }
    }

    var title: String = ""
    var subtitle: String = ""
    var coverUrl: String = ""
    var items: [Item] = []

    static func parse(_ raw: Any?) -> NativeMenuSpec? {
        guard let dict = raw as? [String: Any] else { return nil }
        let rawItems = dict["items"] as? [[String: Any]] ?? []
        guard !rawItems.isEmpty else { return nil }
        return NativeMenuSpec(
            title: dict["title"] as? String ?? "",
            subtitle: dict["subtitle"] as? String ?? "",
            coverUrl: dict["coverUrl"] as? String ?? "",
            items: rawItems.map { Item.parse($0) }
        )
    }

    /// Builds a genuine Apple UIMenu for direct attachment to a UIButton
    /// (`button.menu = ...; button.showsMenuAsPrimaryAction = true`), giving
    /// native iOS 26 Liquid Glass orb-to-menu morphing with zero bridge lag.
    func makeUIMenu(onAction: @escaping (String) -> Void) -> UIMenu {
        let elements = items.compactMap { buildElement($0, onAction: onAction) }
        return UIMenu(title: title, children: elements)
    }

    private func buildElement(_ item: Item, onAction: @escaping (String) -> Void) -> UIMenuElement? {
        let img = item.symbol.isEmpty ? nil : UIImage(systemName: item.symbol)
        if !item.children.isEmpty {
            let kids = item.children.compactMap { buildElement($0, onAction: onAction) }
            guard !kids.isEmpty else { return nil }
            var opts: UIMenu.Options = []
            if item.inline { opts.insert(.displayInline) }
            if item.destructive { opts.insert(.destructive) }
            return UIMenu(title: item.title, subtitle: item.subtitle.isEmpty ? nil : item.subtitle, image: img, options: opts, children: kids)
        }
        var attrs: UIMenuElement.Attributes = []
        if item.disabled { attrs.insert(.disabled) }
        if item.destructive { attrs.insert(.destructive) }
        let state: UIMenuElement.State = item.checked ? .on : .off
        return UIAction(
            title: item.title,
            subtitle: item.subtitle.isEmpty ? nil : item.subtitle,
            image: img,
            attributes: attrs,
            state: state
        ) { _ in
            if !item.id.isEmpty {
                onAction(item.id)
            }
        }
    }
}

/// Anchored iOS 26 Liquid Glass menu overlay for triggers inside Go's Metal
/// SurfaceWindow (e.g., song row •••, playlist row •••). Renders a genuine
/// `UIVisualEffectView(effect: UIGlassEffect(style: .regular))` card that
/// springs out of the tapped button's corner, supports inline section dividers,
/// SF Symbols, checkmarks, destructive rows, and slide-in submenus — without
/// hiding the underlying top/bottom chrome or Now Playing overlay.
final class PhoneGlassMenuPresenter: UIView {
    var onAction: ((String) -> Void)?

    private let dimView = UIView()
    private let cardShadow = UIView()
    private let glassCard = UIVisualEffectView(effect: nil)
    private let headerView = UIView()
    private let backButton = UIButton(type: .system)
    private let coverView = UIImageView()
    private let headerTitle = UILabel()
    private let headerSubtitle = UILabel()
    private let headerDivider = UIView()
    private let scrollView = UIScrollView()
    private let stackView = UIStackView()

    private var rootSpec: NativeMenuSpec?
    private var navStack: [(title: String, items: [NativeMenuSpec.Item])] = []
    private var anchorRect: CGRect = .zero
    private var darkMode = false
    private var reduceTransparency = false
    private var isPresented = false
    private var currentCardFrame: CGRect = .zero

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .clear
        isHidden = true
        isUserInteractionEnabled = false

        dimView.backgroundColor = UIColor.black.withAlphaComponent(0.18)
        dimView.alpha = 0
        let dimTap = UITapGestureRecognizer(target: self, action: #selector(dismissAnimated))
        dimView.addGestureRecognizer(dimTap)
        addSubview(dimView)

        cardShadow.backgroundColor = .clear
        cardShadow.layer.shadowColor = UIColor.black.cgColor
        cardShadow.layer.shadowOpacity = 0.24
        cardShadow.layer.shadowRadius = 26
        cardShadow.layer.shadowOffset = CGSize(width: 0, height: 12)
        addSubview(cardShadow)

        glassCard.backgroundColor = .clear
        cardShadow.addSubview(glassCard)

        headerView.backgroundColor = .clear
        glassCard.contentView.addSubview(headerView)

        let backCfg = UIImage.SymbolConfiguration(pointSize: 13.5, weight: .semibold)
        backButton.setImage(UIImage(systemName: "chevron.left", withConfiguration: backCfg), for: .normal)
        backButton.accessibilityLabel = "返回上一级"
        backButton.addTarget(self, action: #selector(popSubmenu), for: .touchUpInside)
        backButton.isHidden = true
        headerView.addSubview(backButton)

        coverView.contentMode = .scaleAspectFill
        coverView.clipsToBounds = true
        coverView.layer.cornerRadius = 7
        coverView.layer.cornerCurve = .continuous
        coverView.backgroundColor = UIColor.secondarySystemFill
        coverView.isHidden = true
        headerView.addSubview(coverView)

        headerTitle.font = .systemFont(ofSize: 14, weight: .semibold)
        headerTitle.lineBreakMode = .byTruncatingTail
        headerView.addSubview(headerTitle)

        headerSubtitle.font = .systemFont(ofSize: 12, weight: .regular)
        headerSubtitle.lineBreakMode = .byTruncatingTail
        headerView.addSubview(headerSubtitle)

        headerDivider.backgroundColor = UIColor.separator
        headerView.addSubview(headerDivider)

        scrollView.showsVerticalScrollIndicator = true
        scrollView.alwaysBounceVertical = false
        glassCard.contentView.addSubview(scrollView)

        stackView.axis = .vertical
        stackView.spacing = 2
        stackView.alignment = .fill
        scrollView.addSubview(stackView)
    }

    required init?(coder: NSCoder) { fatalError() }

    func present(spec: NativeMenuSpec, anchor: CGRect, dark: Bool, reduceTransparency: Bool) {
        self.rootSpec = spec
        self.navStack = [(title: spec.title, items: spec.items)]
        self.anchorRect = anchor
        self.darkMode = dark
        self.reduceTransparency = reduceTransparency

        let style: UIUserInterfaceStyle = dark ? .dark : .light
        overrideUserInterfaceStyle = style
        glassCard.overrideUserInterfaceStyle = style
        LiquidGlassFactory.applyGlass(
            to: glassCard,
            clear: false,
            interactive: false,
            tint: nil,
            dark: dark,
            cornerRadius: 24,
            reduceTransparency: reduceTransparency
        )

        rebuildContent(animated: false)
        layoutCardFrame()

        isHidden = false
        isUserInteractionEnabled = true
        isPresented = true
        accessibilityViewIsModal = true

        // Anchor spring scale from the triggering control's corner.
        let cardCenter = CGPoint(x: currentCardFrame.midX, y: currentCardFrame.midY)
        let ax = anchor.width > 0 ? anchor.midX : currentCardFrame.maxX - 24
        let ay = anchor.height > 0 ? anchor.midY : currentCardFrame.minY + 24
        let dx = (ax - cardCenter.x) * 0.42
        let dy = (ay - cardCenter.y) * 0.42

        ChromeHaptics.shared.light()
        if UIAccessibility.isReduceMotionEnabled {
            dimView.alpha = 1
            cardShadow.alpha = 1
            cardShadow.transform = .identity
            return
        }

        cardShadow.alpha = 0
        cardShadow.transform = CGAffineTransform(translationX: dx, y: dy).scaledBy(x: 0.72, y: 0.72)
        dimView.alpha = 0

        UIView.animate(
            withDuration: 0.34,
            delay: 0,
            usingSpringWithDamping: 0.82,
            initialSpringVelocity: 0.4,
            options: [.beginFromCurrentState, .allowUserInteraction]
        ) {
            self.dimView.alpha = 1
            self.cardShadow.alpha = 1
            self.cardShadow.transform = .identity
        }
    }

    @objc func dismissAnimated() {
        guard isPresented else { return }
        isPresented = false
        accessibilityViewIsModal = false
        isUserInteractionEnabled = false
        if UIAccessibility.isReduceMotionEnabled {
            isHidden = true
            return
        }
        UIView.animate(withDuration: 0.18, delay: 0, options: [.beginFromCurrentState, .curveEaseIn]) {
            self.dimView.alpha = 0
            self.cardShadow.alpha = 0
            self.cardShadow.transform = CGAffineTransform(scaleX: 0.88, y: 0.88)
        } completion: { _ in
            if !self.isPresented {
                self.isHidden = true
                self.cardShadow.transform = .identity
            }
        }
    }

    func refreshForAccessibility() {
        guard isPresented else { return }
        LiquidGlassFactory.invalidateCache(for: glassCard)
        LiquidGlassFactory.applyGlass(
            to: glassCard,
            clear: false,
            interactive: false,
            tint: nil,
            dark: darkMode,
            cornerRadius: 24,
            reduceTransparency: reduceTransparency
        )
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        dimView.frame = bounds
        if isPresented {
            layoutCardFrame()
        }
    }

    @objc private func popSubmenu() {
        guard navStack.count > 1 else { return }
        ChromeHaptics.shared.selection()
        navStack.removeLast()
        rebuildContent(animated: true)
    }

    private func pushSubmenu(title: String, items: [NativeMenuSpec.Item]) {
        ChromeHaptics.shared.selection()
        navStack.append((title: title, items: items))
        rebuildContent(animated: true)
    }

    private func rebuildContent(animated: Bool) {
        guard let current = navStack.last else { return }
        let atRoot = navStack.count == 1
        let fg: UIColor = darkMode ? .white : .label
        let muted: UIColor = darkMode ? UIColor.white.withAlphaComponent(0.62) : .secondaryLabel
        let sep: UIColor = (darkMode ? UIColor.white : UIColor.black).withAlphaComponent(0.10)

        backButton.isHidden = atRoot
        backButton.tintColor = fg
        headerTitle.textColor = fg
        headerSubtitle.textColor = muted
        headerDivider.backgroundColor = sep

        let showCover = atRoot && !(rootSpec?.coverUrl.isEmpty ?? true)
        coverView.isHidden = !showCover
        if showCover, let url = rootSpec?.coverUrl {
            coverView.image = ChromeArtworkCache.shared.cached(key: url)
            ChromeArtworkCache.shared.load(urlString: url, coverKey: "") { [weak self] img in
                guard let self, self.rootSpec?.coverUrl == url else { return }
                self.coverView.image = img
            }
        }

        headerTitle.text = current.title
        headerSubtitle.text = atRoot ? (rootSpec?.subtitle ?? "") : ""
        headerSubtitle.isHidden = (headerSubtitle.text ?? "").isEmpty

        for v in stackView.arrangedSubviews {
            stackView.removeArrangedSubview(v)
            v.removeFromSuperview()
        }

        appendItems(current.items, fg: fg, muted: muted, sep: sep)
        scrollView.contentOffset = .zero

        if animated && !UIAccessibility.isReduceMotionEnabled {
            UIView.animate(withDuration: 0.24, delay: 0, usingSpringWithDamping: 0.88, initialSpringVelocity: 0.3) {
                self.layoutCardFrame()
            }
        } else {
            layoutCardFrame()
        }
    }

    private func appendItems(_ items: [NativeMenuSpec.Item], fg: UIColor, muted: UIColor, sep: UIColor) {
        var addedAny = false
        for item in items {
            if item.inline && !item.children.isEmpty {
                if addedAny {
                    stackView.addArrangedSubview(makeSeparator(color: sep))
                }
                if !item.title.isEmpty {
                    let lbl = UILabel()
                    lbl.text = item.title
                    lbl.font = .systemFont(ofSize: 11.5, weight: .semibold)
                    lbl.textColor = muted
                    let box = UIView()
                    box.addSubview(lbl)
                    lbl.translatesAutoresizingMaskIntoConstraints = false
                    NSLayoutConstraint.activate([
                        lbl.leadingAnchor.constraint(equalTo: box.leadingAnchor, constant: 14),
                        lbl.trailingAnchor.constraint(equalTo: box.trailingAnchor, constant: -14),
                        lbl.topAnchor.constraint(equalTo: box.topAnchor, constant: 4),
                        lbl.bottomAnchor.constraint(equalTo: box.bottomAnchor, constant: -2),
                    ])
                    stackView.addArrangedSubview(box)
                }
                appendItems(item.children, fg: fg, muted: muted, sep: sep)
                addedAny = true
                continue
            }
            let row = makeRow(item: item, fg: fg, muted: muted)
            stackView.addArrangedSubview(row)
            addedAny = true
        }
    }

    private func makeSeparator(color: UIColor) -> UIView {
        let wrap = UIView()
        wrap.translatesAutoresizingMaskIntoConstraints = false
        wrap.heightAnchor.constraint(equalToConstant: 9).isActive = true
        let line = UIView()
        line.backgroundColor = color
        line.translatesAutoresizingMaskIntoConstraints = false
        wrap.addSubview(line)
        NSLayoutConstraint.activate([
            line.leadingAnchor.constraint(equalTo: wrap.leadingAnchor, constant: 10),
            line.trailingAnchor.constraint(equalTo: wrap.trailingAnchor, constant: -10),
            line.centerYAnchor.constraint(equalTo: wrap.centerYAnchor),
            line.heightAnchor.constraint(equalToConstant: 0.5),
        ])
        return wrap
    }

    private func makeRow(item: NativeMenuSpec.Item, fg: UIColor, muted: UIColor) -> UIControl {
        let btn = MenuRowButton(dark: darkMode)
        btn.isEnabled = !item.disabled
        btn.alpha = item.disabled ? 0.42 : 1.0
        btn.accessibilityLabel = item.title

        let titleColor: UIColor = item.destructive ? .systemRed : fg
        let isSubmenu = !item.children.isEmpty && !item.inline

        var trailingSymbol = item.symbol
        if isSubmenu && trailingSymbol.isEmpty {
            trailingSymbol = "chevron.right"
        }

        btn.configure(
            title: item.title,
            subtitle: item.subtitle,
            leadingCheck: item.checked,
            trailingSymbol: trailingSymbol,
            isSubmenu: isSubmenu,
            titleColor: titleColor,
            mutedColor: muted
        )

        btn.onTap = { [weak self] in
            guard let self else { return }
            if isSubmenu {
                self.pushSubmenu(title: item.title, items: item.children)
            } else {
                ChromeHaptics.shared.light()
                let id = item.id
                self.dismissAnimated()
                if !id.isEmpty {
                    self.onAction?(id)
                }
            }
        }
        return btn
    }

    private func layoutCardFrame() {
        let safe = safeAreaInsets
        let margin: CGFloat = 14
        let cardW = min(max(256, bounds.width - safe.left - safe.right - margin * 2), 296)
        let maxH = max(180, bounds.height - safe.top - safe.bottom - 28)

        let hasHeader = !(headerTitle.text ?? "").isEmpty || !backButton.isHidden || !coverView.isHidden
        let headerH: CGFloat = hasHeader ? (coverView.isHidden ? 44 : 58) : 0

        let contentW = cardW - 16
        stackView.frame = CGRect(x: 8, y: 6, width: contentW, height: 0)
        let fitSize = stackView.systemLayoutSizeFitting(
            CGSize(width: contentW, height: UIView.layoutFittingCompressedSize.height),
            withHorizontalFittingPriority: .required,
            verticalFittingPriority: .fittingSizeLevel
        )
        let contentH = fitSize.height + 12
        let cardH = min(maxH, headerH + contentH)

        // Position near anchor while keeping strictly within safe area.
        let minX = safe.left + margin
        let maxX = max(minX, bounds.width - safe.right - margin - cardW)
        var x: CGFloat
        if anchorRect.width > 0 {
            if anchorRect.midX >= bounds.width * 0.5 {
                x = anchorRect.maxX - cardW
            } else {
                x = anchorRect.minX
            }
        } else {
            x = (bounds.width - cardW) * 0.5
        }
        x = max(minX, min(maxX, x))

        let minY = safe.top + 10
        let maxY = max(minY, bounds.height - safe.bottom - 14 - cardH)
        var y: CGFloat
        if anchorRect.height > 0 {
            if anchorRect.maxY + 8 + cardH <= bounds.height - safe.bottom - 10 {
                y = anchorRect.maxY + 8
            } else if anchorRect.minY - 8 - cardH >= minY {
                y = anchorRect.minY - 8 - cardH
            } else {
                y = maxY
            }
        } else {
            y = (bounds.height - cardH) * 0.5
        }
        y = max(minY, min(maxY, y))

        currentCardFrame = CGRect(x: x, y: y, width: cardW, height: cardH)
        let prevTransform = cardShadow.transform
        cardShadow.transform = .identity
        cardShadow.frame = currentCardFrame
        glassCard.frame = cardShadow.bounds

        headerView.isHidden = !hasHeader
        headerView.frame = CGRect(x: 0, y: 0, width: cardW, height: headerH)
        if hasHeader {
            var leftX: CGFloat = 16
            if !backButton.isHidden {
                backButton.frame = CGRect(x: 6, y: (headerH - 36) * 0.5, width: 36, height: 36)
                leftX = 44
            }
            if !coverView.isHidden {
                coverView.frame = CGRect(x: leftX, y: (headerH - 40) * 0.5, width: 40, height: 40)
                leftX += 50
            }
            let textW = max(40, cardW - leftX - 16)
            if headerSubtitle.isHidden {
                headerTitle.frame = CGRect(x: leftX, y: 0, width: textW, height: headerH)
            } else {
                headerTitle.frame = CGRect(x: leftX, y: headerH * 0.5 - 17, width: textW, height: 19)
                headerSubtitle.frame = CGRect(x: leftX, y: headerH * 0.5 + 2, width: textW, height: 16)
            }
            headerDivider.frame = CGRect(x: 0, y: headerH - 0.5, width: cardW, height: 0.5)
        }

        scrollView.frame = CGRect(x: 0, y: headerH, width: cardW, height: max(0, cardH - headerH))
        stackView.frame = CGRect(x: 8, y: 6, width: contentW, height: fitSize.height)
        scrollView.contentSize = CGSize(width: cardW, height: contentH)
        scrollView.isScrollEnabled = contentH > scrollView.bounds.height + 1
        cardShadow.transform = prevTransform
    }
}

private final class MenuRowButton: UIControl {
    var onTap: (() -> Void)?

    private let dark: Bool
    private let bg = UIView()
    private let checkView = UIImageView()
    private let titleLabel = UILabel()
    private let subtitleLabel = UILabel()
    private let symbolView = UIImageView()

    init(dark: Bool) {
        self.dark = dark
        super.init(frame: .zero)
        translatesAutoresizingMaskIntoConstraints = false
        heightAnchor.constraint(greaterThanOrEqualToConstant: 44).isActive = true

        bg.layer.cornerRadius = 14
        bg.layer.cornerCurve = .continuous
        bg.isUserInteractionEnabled = false
        bg.backgroundColor = .clear
        addSubview(bg)

        checkView.contentMode = .scaleAspectFit
        checkView.isUserInteractionEnabled = false
        addSubview(checkView)

        titleLabel.font = .systemFont(ofSize: 15.5, weight: .regular)
        titleLabel.lineBreakMode = .byTruncatingTail
        titleLabel.isUserInteractionEnabled = false
        addSubview(titleLabel)

        subtitleLabel.font = .systemFont(ofSize: 12, weight: .regular)
        subtitleLabel.lineBreakMode = .byTruncatingTail
        subtitleLabel.isUserInteractionEnabled = false
        addSubview(subtitleLabel)

        symbolView.contentMode = .scaleAspectFit
        symbolView.isUserInteractionEnabled = false
        addSubview(symbolView)

        addTarget(self, action: #selector(handleTap), for: .touchUpInside)
    }

    required init?(coder: NSCoder) { fatalError() }

    func configure(
        title: String,
        subtitle: String,
        leadingCheck: Bool,
        trailingSymbol: String,
        isSubmenu: Bool,
        titleColor: UIColor,
        mutedColor: UIColor
    ) {
        titleLabel.text = title
        titleLabel.textColor = titleColor
        subtitleLabel.text = subtitle
        subtitleLabel.textColor = mutedColor
        subtitleLabel.isHidden = subtitle.isEmpty

        if leadingCheck {
            checkView.image = UIImage(systemName: "checkmark", withConfiguration: UIImage.SymbolConfiguration(pointSize: 13, weight: .bold))
            checkView.tintColor = titleColor
            checkView.isHidden = false
        } else {
            checkView.isHidden = true
        }

        if !trailingSymbol.isEmpty {
            let weight: UIImage.SymbolWeight = isSubmenu ? .semibold : .regular
            let size: CGFloat = isSubmenu ? 13 : 16
            symbolView.image = UIImage(systemName: trailingSymbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: size, weight: weight))
            symbolView.tintColor = isSubmenu ? mutedColor : titleColor.withAlphaComponent(0.85)
            symbolView.isHidden = false
        } else {
            symbolView.isHidden = true
        }
    }

    override var isHighlighted: Bool {
        didSet {
            UIView.animate(withDuration: 0.12) {
                self.bg.backgroundColor = self.isHighlighted
                    ? (self.dark ? UIColor.white.withAlphaComponent(0.14) : UIColor.black.withAlphaComponent(0.08))
                    : .clear
            }
        }
    }

    override func layoutSubviews() {
        super.layoutSubviews()
        bg.frame = bounds
        var leftX: CGFloat = 12
        if !checkView.isHidden {
            checkView.frame = CGRect(x: 10, y: (bounds.height - 16) * 0.5, width: 16, height: 16)
            leftX = 32
        }
        var rightX: CGFloat = bounds.width - 12
        if !symbolView.isHidden {
            symbolView.frame = CGRect(x: bounds.width - 32, y: (bounds.height - 20) * 0.5, width: 20, height: 20)
            rightX = bounds.width - 40
        }
        let textW = max(20, rightX - leftX)
        if subtitleLabel.isHidden {
            titleLabel.frame = CGRect(x: leftX, y: 0, width: textW, height: bounds.height)
        } else {
            titleLabel.frame = CGRect(x: leftX, y: bounds.height * 0.5 - 17, width: textW, height: 19)
            subtitleLabel.frame = CGRect(x: leftX, y: bounds.height * 0.5 + 2, width: textW, height: 15)
        }
    }

    @objc private func handleTap() {
        onTap?()
    }
}
