import UIKit

/// Presents native iOS 26 Liquid Glass modal alerts (text input prompt,
/// destructive confirmation) and native UISheetPresentationController text
/// sheets (playlist/album/podcast descriptions), replacing custom Go shader
/// modal cards on iOS.
final class PhoneGlassModalPresenter: NSObject, UISheetPresentationControllerDelegate {
    var onPromptSubmit: ((String, String) -> Void)?
    var onConfirmAccept: ((String) -> Void)?
    var onDialogCancel: ((String) -> Void)?
    var onTextSheetClosed: (() -> Void)?

    private weak var activeTextSheet: UIViewController?

    func presentTextPrompt(
        id: String,
        title: String,
        message: String,
        placeholder: String,
        initial: String,
        confirmTitle: String,
        dark: Bool
    ) {
        let alert = UIAlertController(
            title: title,
            message: message.isEmpty ? nil : message,
            preferredStyle: .alert
        )
        alert.overrideUserInterfaceStyle = dark ? .dark : .light

        var confirmAction: UIAlertAction!
        alert.addTextField { tf in
            tf.placeholder = placeholder
            tf.text = initial
            tf.clearButtonMode = .whileEditing
            tf.returnKeyType = .done
            NotificationCenter.default.addObserver(
                forName: UITextField.textDidChangeNotification,
                object: tf,
                queue: .main
            ) { _ in
                let trimmed = (tf.text ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                confirmAction.isEnabled = !trimmed.isEmpty
            }
        }

        alert.addAction(UIAlertAction(title: "取消", style: .cancel) { [weak self] _ in
            self?.onDialogCancel?(id)
        })
        confirmAction = UIAlertAction(title: confirmTitle.isEmpty ? "确定" : confirmTitle, style: .default) { [weak self, weak alert] _ in
            let value = alert?.textFields?.first?.text ?? ""
            ChromeHaptics.shared.light()
            self?.onPromptSubmit?(id, value)
        }
        confirmAction.isEnabled = !initial.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        alert.addAction(confirmAction)
        alert.preferredAction = confirmAction

        presentFromTop(alert)
    }

    func presentConfirm(
        id: String,
        title: String,
        message: String,
        confirmTitle: String,
        destructive: Bool,
        dark: Bool
    ) {
        let alert = UIAlertController(
            title: title,
            message: message.isEmpty ? nil : message,
            preferredStyle: .alert
        )
        alert.overrideUserInterfaceStyle = dark ? .dark : .light
        alert.addAction(UIAlertAction(title: "取消", style: .cancel) { [weak self] _ in
            self?.onDialogCancel?(id)
        })
        alert.addAction(UIAlertAction(
            title: confirmTitle.isEmpty ? "确定" : confirmTitle,
            style: destructive ? .destructive : .default
        ) { [weak self] _ in
            ChromeHaptics.shared.medium()
            self?.onConfirmAccept?(id)
        })
        presentFromTop(alert)
    }

    func presentTextSheet(title: String, subtitle: String, body: String, dark: Bool) {
        if let existing = activeTextSheet {
            existing.dismiss(animated: false)
            activeTextSheet = nil
        }

        let vc = NativeTextSheetViewController(sheetTitle: title, subtitle: subtitle, body: body, dark: dark)
        vc.onClose = { [weak self] in
            self?.activeTextSheet = nil
            self?.onTextSheetClosed?()
        }
        let nav = UINavigationController(rootViewController: vc)
        nav.overrideUserInterfaceStyle = dark ? .dark : .light
        nav.modalPresentationStyle = .pageSheet
        if let sheet = nav.sheetPresentationController {
            sheet.detents = [.medium(), .large()]
            sheet.prefersGrabberVisible = true
            sheet.prefersScrollingExpandsWhenScrolledToEdge = true
            sheet.preferredCornerRadius = 28
            sheet.delegate = self
        }
        activeTextSheet = nav
        presentFromTop(nav)
    }

    func presentationControllerDidDismiss(_ presentationController: UIPresentationController) {
        activeTextSheet = nil
        onTextSheetClosed?()
    }

    private func presentFromTop(_ vc: UIViewController) {
        guard var top = Host.shared.root as UIViewController? else {
            PluginHost.present(vc)
            return
        }
        while let next = top.presentedViewController, !next.isBeingDismissed {
            top = next
        }
        top.present(vc, animated: true)
    }
}

private final class NativeTextSheetViewController: UIViewController {
    var onClose: (() -> Void)?

    private let sheetTitle: String
    private let subtitle: String
    private let bodyText: String
    private let dark: Bool

    init(sheetTitle: String, subtitle: String, body: String, dark: Bool) {
        self.sheetTitle = sheetTitle
        self.subtitle = subtitle
        self.bodyText = body
        self.dark = dark
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        overrideUserInterfaceStyle = dark ? .dark : .light
        view.backgroundColor = dark ? UIColor(red: 0.11, green: 0.11, blue: 0.13, alpha: 1) : .systemBackground
        title = subtitle.isEmpty ? sheetTitle : subtitle
        navigationItem.rightBarButtonItem = UIBarButtonItem(
            barButtonSystemItem: .close,
            target: self,
            action: #selector(closeTapped)
        )

        let tv = UITextView()
        tv.translatesAutoresizingMaskIntoConstraints = false
        tv.backgroundColor = .clear
        tv.isEditable = false
        tv.isSelectable = true
        tv.alwaysBounceVertical = true
        tv.textContainerInset = UIEdgeInsets(top: 12, left: 16, bottom: 28, right: 16)
        let para = NSMutableParagraphStyle()
        para.lineHeightMultiple = 1.48
        tv.attributedText = NSAttributedString(
            string: bodyText,
            attributes: [
                .font: UIFont.systemFont(ofSize: 15.5, weight: .regular),
                .foregroundColor: dark ? UIColor.white.withAlphaComponent(0.92) : UIColor.label,
                .paragraphStyle: para,
            ]
        )
        view.addSubview(tv)
        NSLayoutConstraint.activate([
            tv.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
            tv.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            tv.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            tv.bottomAnchor.constraint(equalTo: view.bottomAnchor),
        ])
    }

    @objc private func closeTapped() {
        dismiss(animated: true) { [weak self] in
            self?.onClose?()
        }
    }
}
