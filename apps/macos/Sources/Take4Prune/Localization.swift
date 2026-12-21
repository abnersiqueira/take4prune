import Foundation

enum AppLang {
    case ptBR
    case en

    static func resolve(_ setting: String?) -> AppLang {
        switch setting {
        case "pt-BR", "pt":
            return .ptBR
        case "en":
            return .en
        default:
            let preferred = Locale.preferredLanguages.first ?? "en"
            return preferred.lowercased().hasPrefix("pt") ? .ptBR : .en
        }
    }
}

struct L10n {
    let lang: AppLang
    var isPT: Bool { lang == .ptBR }

    // Header & status
    var scanning: String { isPT ? "Escaneando…" : "Scanning…" }
    var scanningCategories: String { isPT ? "Analisando categorias do disco…" : "Scanning disk categories…" }
    var notScanned: String { isPT ? "Não escaneado" : "Not scanned" }
    var scannedNow: String { isPT ? "Escaneado agora" : "Scanned now" }
    func scannedAgo(_ unit: String) -> String { isPT ? "Há \(unit)" : "Scanned \(unit) ago" }

    // Full Disk Access
    var fdaMessage: String {
        isPT
            ? "Conceda Acesso Total ao Disco para ver todos os caches e a Lixeira. Tudo roda 100% local."
            : "Grant Full Disk Access to inspect all app caches and Trash. Everything stays 100% local."
    }
    var openSystemSettings: String { isPT ? "Abrir Ajustes do Sistema" : "Open System Settings" }
    var checkAgain: String { isPT ? "Verificar de novo" : "Check again" }

    // Hero card
    func freeOf(_ total: String) -> String { isPT ? "livres de \(total)" : "free of \(total)" }
    var safeToReclaim: String { isPT ? "Seguro para liberar" : "Safe to reclaim" }
    var allClean: String { isPT ? "Tudo limpo" : "All clean" }
    var cleanWhatsSafe: String { isPT ? "Limpar o seguro" : "Clean what's safe" }
    var cleaning: String { isPT ? "Limpando…" : "Cleaning…" }
    var lowDiskBadge: String { isPT ? "Disco baixo" : "Low disk" }

    // Trash
    var trashTitle: String { categoryTitle("trash", fallback: "Trash") }
    var emptyTrash: String { isPT ? "Esvaziar Lixeira" : "Empty Trash" }
    var emptyingTrash: String { isPT ? "Esvaziando…" : "Emptying…" }
    var trashIsEmpty: String { isPT ? "Vazia" : "Empty" }
    var trashHasItems: String { isPT ? "Tem itens" : "Has items" }
    var trashUnreadable: String {
        isPT
            ? "Não foi possível ler a Lixeira. Pode faltar o Acesso Total ao Disco."
            : "Could not read the Trash. Full Disk Access may be missing."
    }
    var confirmTrashTitle: String { isPT ? "Esvaziar a Lixeira?" : "Empty the Trash?" }
    func confirmTrashMsg(_ bytes: Int64) -> String {
        let size = bytes > 0 ? " (~\(Formatters.bytes(bytes)))" : ""
        return isPT
            ? "Tudo o que estiver na Lixeira será apagado permanentemente, inclusive o que entrou depois da última verificação\(size). Esta ação não pode ser desfeita."
            : "Everything in the Trash will be permanently deleted, including anything added since the last scan\(size). This cannot be undone."
    }
    func trashEmptied(_ bytes: Int64) -> String {
        let base = isPT ? "Lixeira esvaziada" : "Trash emptied"
        guard bytes > 0 else { return base }
        return base + (isPT ? ": \(Formatters.bytes(bytes)) liberados" : ": \(Formatters.bytes(bytes)) reclaimed")
    }
    func trashPartial(_ bytes: Int64) -> String {
        guard bytes > 0 else {
            return isPT ? "Não foi possível esvaziar a Lixeira." : "The Trash could not be emptied."
        }
        return isPT
            ? "A Lixeira não foi totalmente esvaziada. \(Formatters.bytes(bytes)) liberados. Ficou:"
            : "The Trash was not fully emptied. \(Formatters.bytes(bytes)) reclaimed. Left behind:"
    }
    func remainingReason(_ item: RemainingItem) -> String {
        guard item.permission else { return item.reason }
        return isPT ? "sem permissão para apagar" : "no permission to delete"
    }
    func andMore(_ n: Int) -> String { isPT ? "e mais \(n)" : "and \(n) more" }
    var trashPermissionHint: String {
        isPT
            ? "Pode ser um arquivo bloqueado, de outro usuário ou falta de Acesso Total ao Disco. Vale conferir essa permissão nos Ajustes. Para apps do administrador, esvazie pela Lixeira do Finder, que pede a senha."
            : "It may be a locked file, another user's file, or missing Full Disk Access. That permission is worth checking in System Settings. For apps owned by the administrator, empty the Trash in Finder, which asks for the password."
    }
    var trashBusy: String {
        isPT
            ? "Outra limpeza está em andamento. A Lixeira não foi esvaziada."
            : "Another clean is running. The Trash was not emptied."
    }
    var nothingCleanedStale: String {
        isPT
            ? "Nada foi apagado: a última verificação estava desatualizada. Tente de novo."
            : "Nothing was deleted: the last scan was out of date. Try again."
    }

    // Apps
    var appsTitle: String { "Apps" }
    var appsSubtitle: String { isPT ? "Veja os dados de cada app ou desinstale" : "See each app's data or uninstall it" }
    var includesByName: String { isPT ? "inclui itens pelo nome" : "includes matches by name" }
    var appSections: String { isPT ? "Seções do app" : "App sections" }
    var dataTab: String { isPT ? "Dados" : "Data" }
    var uninstallTab: String { isPT ? "Desinstalar" : "Uninstall" }
    var measuringData: String { isPT ? "Medindo os dados…" : "Measuring data…" }
    var noAppData: String { isPT ? "Este app não guarda dados relevantes." : "This app stores no significant data." }
    var mediaSection: String { isPT ? "Mídias" : "Media" }
    var bigItemsSection: String { isPT ? "Pastas e arquivos grandes" : "Big folders and files" }
    var olderThan: String { isPT ? "Mais antigas que" : "Older than" }
    var anyAge: String { isPT ? "Tudo" : "Any" }
    var otherData: String { isPT ? "Outros" : "Other" }
    var otherDataHint: String {
        isPT ? "Configurações e pedaços menores. Não dá para apagar aqui." : "Settings and smaller pieces. They cannot be deleted here."
    }
    var matchedByNameOnly: String { isPT ? "Associado só pelo nome. Confira antes." : "Matched by name only. Check it first." }
    var needsDiskAccess: String {
        isPT
            ? "Libere o Acesso Total ao Disco para o Take4Prune em Ajustes > Privacidade e Segurança."
            : "Give Take4Prune Full Disk Access in Settings > Privacy & Security."
    }
    func fileCount(_ n: Int) -> String {
        "\(n.formatted(.number.locale(Locale(identifier: isPT ? "pt_BR" : "en_US")))) " + (isPT ? (n == 1 ? "arquivo" : "arquivos") : (n == 1 ? "file" : "files"))
    }
    func confirmDataTitle(_ size: String, app: String, useTrash: Bool) -> String {
        guard useTrash else { return isPT ? "Apagar \(size) de dados do \(app)?" : "Delete \(size) of \(app)'s data?" }
        return isPT ? "Mover \(size) de dados do \(app) para a Lixeira?" : "Move \(size) of \(app)'s data to the Trash?"
    }
    func confirmDataMsg(app: String, media: Bool, database: Bool, useTrash: Bool) -> String {
        var parts = [isPT ? "Se o \(app) estiver aberto, ele será fechado." : "If \(app) is open, it will quit."]
        if media { parts.append(isPT ? "O app pode não conseguir baixar essas mídias de novo." : "The app may not be able to download this media again.") }
        if database { parts.append(isPT ? "Inclui banco de dados: conversas ou contas podem ser perdidas." : "Includes a database: conversations or accounts may be lost.") }
        parts.append(useTrash
            ? (isPT ? "Os arquivos ficam na Lixeira até você esvaziá-la." : "The files stay in the Trash until you empty it.")
            : cannotBeUndone)
        return parts.joined(separator: " ")
    }

    // Uninstall
    var searchApps: String { isPT ? "Buscar app" : "Search apps" }
    var measuringApps: String { isPT ? "Medindo os apps…" : "Measuring apps…" }
    var noAppsFound: String { isPT ? "Nenhum app encontrado" : "No apps found" }
    var leftoversTitle: String { isPT ? "Sobras de apps removidos" : "Leftovers from removed apps" }
    var leftoversWarning: String {
        isPT ? "Pode conter dados de apps em uso. Confira cada item." : "May include data from apps in use. Check each item."
    }
    var noLeftovers: String { isPT ? "Nenhuma sobra encontrada" : "No leftovers found" }
    var matchedByName: String { isPT ? "Associados pelo nome" : "Matched by name" }
    var willNotBeTouched: String { isPT ? "Não será tocado" : "Will not be touched" }
    var homeFolder: String { isPT ? "Pasta pessoal" : "Home folder" }
    var pendingTitle: String { isPT ? "Pendências" : "Pending" }
    func pendingFrom(_ app: String) -> String { isPT ? "Ficou para trás ao remover o \(app)" : "Stayed behind when \(app) was removed" }
    var tryAgain: String { isPT ? "Tentar de novo" : "Try again" }
    var showInFinder: String { isPT ? "Mostrar no Finder" : "Show in Finder" }
    var moveToTrash: String { isPT ? "Mover para a Lixeira" : "Move to Trash" }
    var movingToTrash: String { isPT ? "Movendo…" : "Moving…" }
    var delete: String { isPT ? "Apagar" : "Delete" }
    var deleting: String { isPT ? "Apagando…" : "Deleting…" }
    var cannotBeUndone: String { isPT ? "Esta ação não pode ser desfeita." : "This cannot be undone." }
    var noAccess: String { isPT ? "sem acesso" : "no access" }
    var needsAdminPassword: String { isPT ? "Pede a senha do administrador" : "Asks for the administrator password" }
    func appStillOpen(_ app: String) -> String {
        isPT ? "O \(app) continua aberto. Feche-o e tente de novo." : "\(app) is still open. Quit it and try again."
    }
    func movedToTrash(_ size: String) -> String {
        isPT ? "\(size) na Lixeira. Esvazie-a para liberar o espaço." : "\(size) in the Trash. Empty it to free the space."
    }
    func inTrash(_ size: String) -> String { isPT ? "\(size) na Lixeira" : "\(size) in the Trash" }
    func caskHint(_ cask: String) -> String {
        isPT
            ? "Instalado pelo Homebrew. Depois, rode: brew uninstall --cask \(cask)"
            : "Installed with Homebrew. Afterwards, run: brew uninstall --cask \(cask)"
    }
    func confirmUninstallTitle(_ count: Int, useTrash: Bool) -> String {
        guard useTrash else {
            return isPT ? "Apagar \(count) item(ns) em definitivo?" : "Permanently delete \(count) item(s)?"
        }
        return isPT ? "Mover \(count) item(ns) para a Lixeira?" : "Move \(count) item(s) to the Trash?"
    }
    func confirmUninstallMsg(app: String?, needsPassword: Bool, useTrash: Bool) -> String {
        var parts: [String] = []
        if let app { parts.append(isPT ? "Se o \(app) estiver aberto, ele será fechado." : "If \(app) is open, it will quit.") }
        if needsPassword { parts.append(isPT ? "O macOS vai pedir a senha do administrador." : "macOS will ask for the administrator password.") }
        parts.append(useTrash
            ? (isPT ? "Você pode restaurar os itens pela Lixeira do Finder." : "You can put the items back from the Trash in Finder.")
            : cannotBeUndone)
        return parts.joined(separator: " ")
    }

    // Growth radar
    var growthRadarTitle: String { isPT ? "Radar de crescimento" : "Growth radar" }
    func sinceTime(_ time: String) -> String { isPT ? "Desde \(time)" : "Since \(time)" }

    // Categories
    func categoryTitle(_ id: String, fallback: String) -> String {
        guard isPT else { return fallback }
        switch id {
        case "worktrees": return "Worktrees de agentes"
        case "app_caches": return "Caches de apps"
        case "electron_caches": return "Caches Electron e browsers"
        case "large_files": return "Arquivos grandes"
        case "installers": return "Instaladores antigos"
        case "package_caches": return "Caches de pacotes"
        case "dev_runtimes": return "Runtimes e browsers dev"
        case "docker": return "Docker"
        case "node_modules": return "node_modules ociosos"
        case "build_output": return "Saídas de build"
        case "xcode": return "Xcode"
        case "tm_snapshots": return "Snapshots Time Machine"
        case "git_debris": return "Resíduos do Git"
        case "old_projects": return "Projetos antigos"
        case "ai_models": return "Modelos de IA locais"
        case "trash": return "Lixeira"
        default: return fallback
        }
    }

    var nothingToClean: String { isPT ? "Nada para limpar" : "Nothing to clean" }
    var safeWord: String { isPT ? "seguro" : "safe" }
    var toReviewWord: String { isPT ? "revisar" : "to review" }
    var safeBadge: String { isPT ? "Seguro" : "Safe" }
    var reviewBadge: String { isPT ? "Revisar" : "Review" }

    // Detail view
    var back: String { isPT ? "Voltar" : "Back" }
    var save: String { isPT ? "Salvar" : "Save" }
    func selectSafe(_ count: Int) -> String { isPT ? "Selecionar seguros (\(count))" : "Select safe (\(count))" }
    var selectAll: String { isPT ? "Selecionar tudo" : "Select all" }
    var clearSelection: String { isPT ? "Limpar" : "Clear" }
    var safeSection: String { isPT ? "Seguro para limpar" : "Safe to clean" }
    var reviewSection: String { isPT ? "Revisar antes de limpar" : "Review before cleaning" }
    func selectedCount(_ n: Int) -> String { isPT ? "\(n) selecionado(s)" : "\(n) selected" }
    var chooseItemsAbove: String { isPT ? "Escolha itens acima" : "Choose items above" }
    var cleanSelected: String { isPT ? "Limpar selecionados" : "Clean selected" }
    var moveToTrashClean: String { isPT ? "Mover p/ Lixeira / Limpar" : "Move to Trash / Clean" }
    var revealInFinder: String { isPT ? "Mostrar no Finder" : "Reveal in Finder" }
    var ignoreItem: String { isPT ? "Ignorar este item (nunca sugerir)" : "Ignore this item (never suggest)" }
    var cancel: String { isPT ? "Cancelar" : "Cancel" }

    // Confirmations
    var confirmSafeTitle: String { isPT ? "Limpar itens seguros?" : "Clean safe items?" }
    var confirmSafeMsg: String {
        isPT
            ? "Apenas itens regeneráveis serão removidos: caches, worktrees limpos e node_modules/builds de projetos parados. Nenhum arquivo seu será tocado."
            : "Only regeneratable items will be removed: caches, idle clean worktrees, and node_modules/builds of idle projects. Nothing uniquely yours is touched."
    }
    func confirmCleanAmount(_ bytes: String) -> String { isPT ? "Limpar \(bytes)" : "Clean \(bytes)" }
    func confirmSelectedTitle(_ n: Int) -> String { isPT ? "Limpar \(n) item(ns) selecionado(s)?" : "Clean \(n) selected item(s)?" }

    // Footer & History
    var openAndFree: String { isPT ? "Take4Prune · Livre e Local" : "Take4Prune · Open & Free" }
    func savedTotal(_ bytes: String) -> String { isPT ? "Liberou \(bytes) no total" : "Saved \(bytes) total" }
    var historyTitle: String { isPT ? "Histórico" : "History" }
    var totalReclaimed: String { isPT ? "Total recuperado" : "Total reclaimed" }
    var cleanRuns: String { isPT ? "Limpezas" : "Clean runs" }
    var patchesSaved: String { isPT ? "Patches salvos" : "Patches saved" }
    var recentCleans: String { isPT ? "Limpezas recentes" : "Recent cleans" }
    var noHistoryYet: String {
        isPT
            ? "Nenhuma limpeza registrada ainda. Quando você limpar espaço, o histórico aparecerá aqui."
            : "No clean runs recorded yet. Once you reclaim disk space, your history will appear here."
    }
    var openPatchesFolder: String { isPT ? "Abrir pasta de patches" : "Open patches folder" }

    // Settings
    var settingsTitle: String { isPT ? "Configurações" : "Settings" }
    var generalAutomation: String { isPT ? "Geral e automação" : "General & automation" }
    var generalSubtitle: String { isPT ? "Idioma, barra de menu, inicialização e alertas automáticos." : "Language, menu bar, startup, and automatic alerts." }
    var languageLabel: String { isPT ? "Idioma" : "Language" }
    var menuBarLabelTitle: String { isPT ? "Contador na barra" : "Menu bar counter" }
    var menuBarSafe: String { isPT ? "Seguro" : "Safe" }
    var menuBarTotal: String { isPT ? "Total" : "Total" }
    var menuBarFree: String { isPT ? "Livre" : "Free" }
    var launchAtLogin: String { isPT ? "Iniciar com o Mac" : "Launch at login" }
    var autoCleanDaily: String { isPT ? "Auto-limpeza diária segura" : "Daily safe auto-clean" }
    var lowDiskAlerts: String { isPT ? "Alertas de disco baixo" : "Low disk alerts" }
    var lowDiskThreshold: String { isPT ? "Avisar abaixo de" : "Alert below" }

    var projectFoldersTitle: String { isPT ? "Pastas de projetos" : "Project scan folders" }
    var projectFoldersSub: String { isPT ? "Onde o Take4Prune procura repositórios, node_modules, .venv e builds." : "Where Take4Prune looks for repos, node_modules, .venv, and builds." }
    var addFolder: String { isPT ? "Adicionar pasta…" : "Add folder…" }

    var thresholdsTitle: String { isPT ? "Limites de segurança" : "Safety thresholds" }
    var thresholdsSub: String { isPT ? "Define quando itens viram candidatos a limpeza." : "Controls when items transition from active to cleanable." }
    var idleProjectLabel: String { isPT ? "Projeto ocioso (node_modules/builds)" : "Idle project (node_modules/builds)" }
    var oldProjectsLabel: String { isPT ? "Projetos antigos" : "Old projects threshold" }
    var worktreeGuardLabel: String { isPT ? "Proteção de worktree ativo" : "Active worktree guard" }
    var largeFilesMinLabel: String { isPT ? "Tamanho mín. arquivos grandes" : "Large files minimum" }
    var oldInstallersLabel: String { isPT ? "Instaladores antigos (.dmg/.pkg)" : "Old installers (.dmg/.pkg)" }
    var buildxKeepLabel: String { isPT ? "Manter cache Docker buildx" : "Keep Docker buildx cache" }
    var daysUnit: String { isPT ? "dias" : "days" }
    var hoursUnit: String { isPT ? "horas" : "hours" }

    var ignoredItemsTitle: String { isPT ? "Itens ignorados" : "Ignored items" }
    var ignoredItemsSub: String { isPT ? "Caminhos protegidos que nunca serão sugeridos para limpeza." : "Protected paths that will never be suggested for cleanup." }
    var noIgnoredItems: String { isPT ? "Nenhum item ignorado." : "No ignored items." }

    var safetyBackupsTitle: String { isPT ? "Segurança e permissões" : "Safety & permissions" }
    var safetyBackupsSub: String { isPT ? "Lixeira, backups .patch de worktrees e acesso ao disco do macOS." : "Trash, worktree .patch backups and macOS disk permissions." }
    var useTrash: String { isPT ? "Mover para a Lixeira em vez de apagar" : "Move to Trash instead of deleting" }
    var useTrashHint: String {
        isPT
            ? "Vale para apps desinstalados e itens que você revisa. Desligado, eles são apagados na hora, sem volta."
            : "For uninstalled apps and items you review. When off, they are deleted at once, for good."
    }
    var worktreePatches: String { isPT ? "Backups de worktrees" : "Worktree patch backups" }
    var openFolder: String { isPT ? "Abrir pasta" : "Open Folder" }
    var fullDiskAccess: String { isPT ? "Acesso Total ao Disco" : "Full Disk Access" }
    var systemSettings: String { isPT ? "Ajustes do Sistema" : "System Settings" }

    // Banners & notifications
    func reclaimedBanner(_ bytes: String, count: Int) -> String {
        isPT ? "Liberados \(bytes) em \(count) item(ns)" : "Reclaimed \(bytes) across \(count) item(s)"
    }
    var itemIgnoredBanner: String { isPT ? "Item adicionado à lista de ignorados" : "Item added to ignored list" }
    var settingsSavedBanner: String { isPT ? "Configurações salvas" : "Settings saved" }
}
