package scanner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// colimaHome follows Colima's own rules to find its folder.
func colimaHome() string {
	if dir := os.Getenv("COLIMA_HOME"); dir != "" && pathExists(dir) {
		return dir
	}
	dir := filepath.Join(platform.HomeDir(), ".colima")
	if pathExists(dir) {
		return dir
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "colima")
	}
	if runtime.GOOS == "linux" {
		return filepath.Join(platform.HomeDir(), ".config", "colima")
	}
	return dir
}

var profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// limaName is what Colima calls a profile's VM and its data disk.
func limaName(profile string) string {
	if profile == "default" {
		return "colima"
	}
	return "colima-" + profile
}

// colimaItems offers stopped profiles and data disks without a VM. Both may hold volumes and databases.
func colimaItems(cfg model.Settings) []model.CleanupItem {
	lima := filepath.Join(colimaHome(), "_lima")
	instances, err := os.ReadDir(lima)
	if err != nil {
		return nil
	}
	var items []model.CleanupItem
	add := func(item model.CleanupItem, paths ...string) {
		for _, p := range paths {
			if touchesExcluded(p, cfg.ExcludePaths) {
				return
			}
			item.SizeBytes += DirSizeBounded(p, 2*time.Second)
		}
		if item.SizeBytes < MinReportSizeBytes {
			return
		}
		item.ID = MakeItemID(model.CatDocker, item.Path)
		item.CategoryID, item.Kind, item.Safety = model.CatDocker, kindColima, model.SafetyReview
		items = append(items, item)
	}

	if CommandExists("colima") {
		out, err := RunCommand(20*time.Second, "", "colima", "list", "--json")
		if err != nil {
			return nil
		}
		for line := range strings.Lines(out) {
			var p struct{ Name, Status string }
			if json.Unmarshal([]byte(line), &p) != nil || p.Status != "Stopped" || !profileName.MatchString(p.Name) {
				continue
			}
			vm := filepath.Join(lima, limaName(p.Name))
			disk := filepath.Join(lima, "_disks", limaName(p.Name))
			if !pathExists(vm) || pathExists(filepath.Join(disk, "in_use_by")) {
				continue
			}
			add(model.CleanupItem{
				Name:     "Colima: " + p.Name,
				Subtitle: cfg.Tr("Máquina virtual parada", "Stopped virtual machine") + lastUsed(cfg, vm),
				Path:     vm,
				Action:   model.ActionCommand,
				Command:  []string{"colima", "delete", "--force", "--data", "--profile", p.Name},
				Reason:   cfg.Tr("O perfil está parado.", "The profile is stopped."),
				Recreation: cfg.Tr(
					"Apaga a VM inteira e de vez: imagens, containers, volumes e bancos de dados dela vão junto.",
					"Deletes the whole VM for good, with its images, containers, volumes and databases."),
			}, vm, disk)
		}
	}

	disks, _ := os.ReadDir(filepath.Join(lima, "_disks"))
	for _, d := range disks {
		disk := filepath.Join(lima, "_disks", d.Name())
		if !d.IsDir() || pathExists(filepath.Join(lima, d.Name())) || pathExists(filepath.Join(disk, "in_use_by")) ||
			usedByInstance(lima, instances, d.Name()) {
			continue
		}
		add(model.CleanupItem{
			Name:     cfg.Tr("Disco do Colima: ", "Colima disk: ") + d.Name(),
			Subtitle: cfg.Tr("Sem máquina virtual", "No virtual machine") + lastUsed(cfg, disk),
			Path:     disk,
			Action:   model.ActionTrashPath,
			Reason:   cfg.Tr("A máquina virtual deste disco não existe mais.", "This disk's virtual machine no longer exists."),
			Recreation: cfg.Tr(
				"Pode ter volumes e bancos de dados, que voltam se você recriar o perfil; apagar o disco leva tudo junto.",
				"It may hold volumes and databases, which come back if you recreate the profile; deleting it takes them all."),
		}, disk)
	}
	return items
}

// usedByInstance reports whether another VM's lima.yaml names the disk. One it cannot read counts as using it.
func usedByInstance(lima string, instances []os.DirEntry, disk string) bool {
	named := regexp.MustCompile(`(?m)^[\s-]*(?:name:\s*)?["']?` + regexp.QuoteMeta(disk) + `["']?\s*$`)
	for _, e := range instances {
		if !e.IsDir() || strings.HasPrefix(e.Name(), "_") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(lima, e.Name(), "lima.yaml"))
		if err != nil || named.Match(data) {
			return true
		}
	}
	return false
}

// lastUsed says when the newest file of a VM or disk changed.
func lastUsed(cfg model.Settings, dir string) string {
	var latest time.Time
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	if latest.IsZero() {
		return ""
	}
	return fmt.Sprintf(cfg.Tr(" · último uso há %d dia(s)", " · last used %d day(s) ago"), int(time.Since(latest).Hours()/24))
}

// ColimaVM is the virtual machine behind the Docker daemon in use.
type ColimaVM struct {
	profile string
	dirs    []string
}

// DockerVM returns the Colima VM that runs the Docker daemon, or nil if something else does.
func DockerVM() *ColimaVM {
	out, err := RunCommand(5*time.Second, "", "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}")
	socket, isSocket := strings.CutPrefix(strings.TrimSpace(out), "unix://")
	if err != nil || !isSocket {
		return nil
	}
	socket, err = filepath.EvalSymlinks(socket) // such as /var/run/docker.sock
	if err != nil || filepath.Base(socket) != "docker.sock" {
		return nil
	}
	home := colimaHome()
	profile := filepath.Base(filepath.Dir(socket))
	if sameFile(filepath.Dir(socket), home) {
		profile = "default" // its old address, which Colima keeps
	} else if !sameFile(filepath.Dir(filepath.Dir(socket)), home) {
		return nil
	}
	lima, name := filepath.Join(home, "_lima"), limaName(profile)
	if !profileName.MatchString(profile) || !pathExists(filepath.Join(lima, name)) {
		return nil
	}
	return &ColimaVM{profile: profile, dirs: []string{filepath.Join(lima, name), filepath.Join(lima, "_disks", name)}}
}

// Usage returns how much of the Mac's disk the VM occupies.
func (vm *ColimaVM) Usage() int64 {
	var total int64
	for _, d := range vm.dirs {
		total += DirSize(d)
	}
	return total
}

// TrimPause is how long Trim waits for containerd to finish releasing layers.
var TrimPause = 15 * time.Second

// Trim makes the VM give back to the system the space that Docker freed inside it. Docker releases layers
// in the background, so it repeats until the VM shrinks by about expected, at most three times.
func (vm *ColimaVM) Trim(before, expected int64) error {
	var err error
	for i := range 3 {
		if i > 0 {
			time.Sleep(TrimPause)
		}
		_, err = RunCommand(2*time.Minute, "", "colima", "ssh", "--profile", vm.profile, "--", "sudo", "fstrim", "-a")
		if err == nil && before-vm.Usage() >= expected/10*9 {
			break
		}
	}
	return err
}
