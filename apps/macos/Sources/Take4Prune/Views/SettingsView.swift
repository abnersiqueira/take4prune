import AppKit
import SwiftUI

struct SettingsView: View {
    @ObservedObject var store: PruneStore
    @State private var draft: AppSettings?

    private var l10n: L10n {
        L10n(lang: AppLang.resolve(draft?.language ?? store.settings?.language))
    }

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Button {
                    withAnimation(.easeInOut(duration: 0.16)) {
                        store.showingSettings = false
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "chevron.left")
                            .font(.system(size: 12, weight: .bold))
                        Text(l10n.back)
                            .font(.system(size: 12.5, weight: .medium))
                    }
                    .foregroundColor(Theme.textSecondary)
                }
                .buttonStyle(.plain)

                Spacer()

                Text(l10n.settingsTitle)
                    .font(.system(size: 13.5, weight: .bold))
                    .foregroundColor(Theme.textPrimary)

                Spacer()

                Button(l10n.save) {
                    if let draft {
                        Task {
                            await store.saveSettings(draft)
                            store.showingSettings = false
                        }
                    }
                }
                .font(.system(size: 12.5, weight: .semibold))
                .foregroundColor(Theme.emerald)
                .buttonStyle(.plain)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 12)
            .overlay(Rectangle().fill(Theme.border).frame(height: 1), alignment: .bottom)

            if let binding = Binding($draft) {
                ScrollView(.vertical, showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 14) {
                        // General, Language, Launch at Login, Auto-Clean, Low Disk Alerts
                        settingsCard(title: l10n.generalAutomation, subtitle: l10n.generalSubtitle) {
                            VStack(spacing: 10) {
                                HStack {
                                    Text(l10n.languageLabel)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                    Spacer()
                                    Picker("", selection: binding.language) {
                                        Text("Auto").tag("auto")
                                        Text("PT-BR").tag("pt-BR")
                                        Text("EN").tag("en")
                                    }
                                    .pickerStyle(.segmented)
                                    .frame(width: 170)
                                    .controlSize(.small)
                                }

                                HStack {
                                    Text(l10n.menuBarLabelTitle)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                    Spacer()
                                    Picker("", selection: binding.menuBarDisplay) {
                                        Text(l10n.menuBarSafe).tag("safe")
                                        Text(l10n.menuBarTotal).tag("total")
                                        Text(l10n.menuBarFree).tag("free")
                                    }
                                    .pickerStyle(.segmented)
                                    .frame(width: 170)
                                    .controlSize(.small)
                                }

                                Toggle(isOn: Binding(
                                    get: { store.launchAtLoginEnabled },
                                    set: { store.setLaunchAtLogin($0) }
                                )) {
                                    Text(l10n.launchAtLogin)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                }
                                .toggleStyle(.switch)
                                .controlSize(.small)

                                Toggle(isOn: binding.autoCleanSafeDaily) {
                                    Text(l10n.autoCleanDaily)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                }
                                .toggleStyle(.switch)
                                .controlSize(.small)

                                Toggle(isOn: binding.lowDiskAlerts) {
                                    Text(l10n.lowDiskAlerts)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                }
                                .toggleStyle(.switch)
                                .controlSize(.small)

                                if binding.wrappedValue.lowDiskAlerts {
                                    stepperRow(l10n.lowDiskThreshold, value: binding.lowDiskThresholdGB, range: 5...50, step: 5, unit: "GB")
                                }
                            }
                        }

                        // Scan roots
                        settingsCard(title: l10n.projectFoldersTitle, subtitle: l10n.projectFoldersSub) {
                            VStack(spacing: 6) {
                                ForEach(binding.wrappedValue.scanRoots, id: \.self) { root in
                                    HStack {
                                        Text(root.replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                                            .font(.system(size: 11.5, design: .monospaced))
                                            .foregroundColor(Theme.textPrimary)
                                            .lineLimit(1)
                                        Spacer()
                                        Button {
                                            draft?.scanRoots.removeAll { $0 == root }
                                        } label: {
                                            Image(systemName: "minus.circle.fill")
                                                .foregroundColor(Theme.textSecondary)
                                        }
                                        .buttonStyle(.plain)
                                    }
                                    .padding(.vertical, 2)
                                }

                                Button {
                                    pickFolder()
                                } label: {
                                    HStack {
                                        Image(systemName: "plus.circle")
                                        Text(l10n.addFolder)
                                    }
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundColor(Theme.emerald)
                                }
                                .buttonStyle(.plain)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(.top, 4)
                            }
                        }

                        // Thresholds
                        settingsCard(title: l10n.thresholdsTitle, subtitle: l10n.thresholdsSub) {
                            VStack(spacing: 10) {
                                stepperRow(l10n.idleProjectLabel, value: binding.idleProjectDays, range: 3...180, unit: l10n.daysUnit)
                                stepperRow(l10n.oldProjectsLabel, value: binding.oldProjectDays, range: 30...365, unit: l10n.daysUnit)
                                stepperRow(l10n.worktreeGuardLabel, value: binding.worktreeRecentHours, range: 1...72, unit: l10n.hoursUnit)
                                stepperRow(l10n.oldInstallersLabel, value: binding.installerOldDays, range: 1...90, unit: l10n.daysUnit)
                                stepperRow(l10n.largeFilesMinLabel, value: Binding(
                                    get: { Int(binding.wrappedValue.largeFileMinMB) },
                                    set: { binding.wrappedValue.largeFileMinMB = Int64($0) }
                                ), range: 50...2000, step: 50, unit: "MB")
                                stepperRow(l10n.buildxKeepLabel, value: binding.buildxKeepGB, range: 0...20, unit: "GB")
                            }
                        }

                        // Ignored items (exclude_paths)
                        settingsCard(title: l10n.ignoredItemsTitle, subtitle: l10n.ignoredItemsSub) {
                            if binding.wrappedValue.excludePaths.isEmpty {
                                Text(l10n.noIgnoredItems)
                                    .font(.system(size: 11.5))
                                    .foregroundColor(Theme.textDim)
                            } else {
                                VStack(spacing: 6) {
                                    ForEach(binding.wrappedValue.excludePaths, id: \.self) { path in
                                        HStack {
                                            Text(path.replacingOccurrences(of: NSHomeDirectory(), with: "~"))
                                                .font(.system(size: 11, design: .monospaced))
                                                .foregroundColor(Theme.textPrimary)
                                                .lineLimit(1)
                                            Spacer()
                                            Button {
                                                draft?.excludePaths.removeAll { $0 == path }
                                            } label: {
                                                Image(systemName: "xmark.circle.fill")
                                                    .foregroundColor(Theme.textSecondary)
                                            }
                                            .buttonStyle(.plain)
                                        }
                                        .padding(.vertical, 2)
                                    }
                                }
                            }
                        }

                        // Backups & Permissions
                        settingsCard(title: l10n.safetyBackupsTitle, subtitle: l10n.safetyBackupsSub) {
                            VStack(alignment: .leading, spacing: 10) {
                                Toggle(isOn: binding.useTrash) {
                                    Text(l10n.useTrash)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                    Text(l10n.useTrashHint)
                                        .font(.system(size: 11))
                                        .foregroundColor(Theme.textSecondary)
                                        .fixedSize(horizontal: false, vertical: true)
                                }
                                .toggleStyle(.switch)
                                .controlSize(.small)

                                HStack {
                                    Text(l10n.worktreePatches)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                    Spacer()
                                    Button(l10n.openFolder) {
                                        store.openPatchBackupsFolder()
                                    }
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundColor(Theme.emerald)
                                    .buttonStyle(.plain)
                                }

                                HStack {
                                    Text(l10n.fullDiskAccess)
                                        .font(.system(size: 12))
                                        .foregroundColor(Theme.textPrimary)
                                    Spacer()
                                    Button(l10n.systemSettings) {
                                        store.openFullDiskAccessSettings()
                                    }
                                    .font(.system(size: 11.5, weight: .semibold))
                                    .foregroundColor(Theme.emerald)
                                    .buttonStyle(.plain)
                                }
                            }
                        }

                        Text("Take4Prune v\(Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "") · macOS, Linux & Windows")
                            .font(.system(size: 11))
                            .foregroundColor(Theme.textDim)
                            .frame(maxWidth: .infinity, alignment: .center)
                            .padding(.top, 4)
                    }
                    .padding(14)
                }
            } else {
                Spacer()
                ProgressView()
                Spacer()
            }
        }
        .onAppear {
            draft = store.settings
            store.refreshLaunchAtLoginStatus()
        }
    }

    private func settingsCard<Content: View>(title: String, subtitle: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.system(size: 12.5, weight: .bold))
                .foregroundColor(Theme.textPrimary)
            Text(subtitle)
                .font(.system(size: 11))
                .foregroundColor(Theme.textSecondary)
            content()
                .padding(.top, 4)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Theme.card))
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(Theme.border, lineWidth: 1))
    }

    private func stepperRow(_ label: String, value: Binding<Int>, range: ClosedRange<Int>, step: Int = 1, unit: String) -> some View {
        HStack {
            Text(label)
                .font(.system(size: 11.5))
                .foregroundColor(Theme.textPrimary)
            Spacer()
            Text("\(value.wrappedValue) \(unit)")
                .font(.system(size: 11.5, weight: .semibold, design: .rounded))
                .monospacedDigit()
                .foregroundColor(Theme.emerald)
            Stepper("", value: value, in: range, step: step)
                .labelsHidden()
                .controlSize(.small)
        }
    }

    private func pickFolder() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        if panel.runModal() == .OK, let url = panel.url {
            let path = url.path
            if draft?.scanRoots.contains(path) == false {
                draft?.scanRoots.append(path)
            }
        }
    }
}
