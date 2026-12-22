package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abnersiqueira/take4prune/core/internal/model"
	"github.com/abnersiqueira/take4prune/core/internal/platform"
)

// ScanAIModels locates locally downloaded LLMs & weights (Ollama, HuggingFace, LM Studio, Jan, MLX).
// Always classified as Review because models are multi-GB and slow to re-download.
func ScanAIModels(cfg model.Settings) model.CategoryReport {
	cat := model.CategoryReport{
		ID:          model.CatAIModels,
		Title:       "Local AI models",
		Description: "Downloaded weights from Ollama, Hugging Face, LM Studio, and local runtimes.",
		Icon:        "brain",
		Order:       11,
		Available:   true,
	}

	home := platform.HomeDir()

	// 1. Ollama models
	ollamaDir := filepath.Join(home, ".ollama", "models")
	if info, err := os.Stat(ollamaDir); err == nil && info.IsDir() && !IsExcluded(ollamaDir, cfg.ExcludePaths) {
		size := DirSizeBounded(ollamaDir, 3*time.Second)
		if size >= 10*1024*1024 {
			mod := info.ModTime()
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:           MakeItemID(model.CatAIModels, ollamaDir),
				CategoryID:   model.CatAIModels,
				Name:         "Ollama models",
				Subtitle:     FriendlyPath(ollamaDir),
				Path:         ollamaDir,
				SizeBytes:    size,
				Safety:       model.SafetyReview,
				Action:       model.ActionTrashPath,
				Reason:       "Locally downloaded Ollama model weights and manifests.",
				Recreation:   "`ollama pull <model>` downloads any model again when needed.",
				LastModified: &mod,
			})
		}
	}

	// 2. Hugging Face Hub cached models (per-model folder so user can cherry-pick!)
	hfHub := filepath.Join(home, ".cache", "huggingface", "hub")
	if entries, err := os.ReadDir(hfHub); err == nil {
		for _, e := range entries {
			if !e.IsDir() || !strings.HasPrefix(e.Name(), "models--") {
				continue
			}
			fullPath := filepath.Join(hfHub, e.Name())
			if IsExcluded(fullPath, cfg.ExcludePaths) {
				continue
			}
			size := DirSizeBounded(fullPath, 2*time.Second)
			if size < 25*1024*1024 {
				continue
			}
			prettyName := strings.ReplaceAll(strings.TrimPrefix(e.Name(), "models--"), "--", "/")
			info, _ := e.Info()
			var mod *time.Time
			if info != nil {
				t := info.ModTime()
				mod = &t
			}
			cat.Items = append(cat.Items, model.CleanupItem{
				ID:           MakeItemID(model.CatAIModels, fullPath),
				CategoryID:   model.CatAIModels,
				Name:         prettyName,
				Subtitle:     "Hugging Face cache",
				Path:         fullPath,
				SizeBytes:    size,
				Safety:       model.SafetyReview,
				Action:       model.ActionTrashPath,
				Reason:       "Cached Hugging Face model snapshot.",
				Recreation:   "Re-downloads automatically from Hugging Face when loaded again.",
				LastModified: mod,
			})
		}
	}

	// 3. LM Studio models (both legacy ~/.cache/lm-studio/models and ~/.lmstudio/models)
	lmDirs := []string{
		filepath.Join(home, ".cache", "lm-studio", "models"),
		filepath.Join(home, ".lmstudio", "models"),
	}
	for _, dir := range lmDirs {
		if IsExcluded(dir, cfg.ExcludePaths) {
			continue
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		size := DirSizeBounded(dir, 3*time.Second)
		if size < 25*1024*1024 {
			continue
		}
		mod := info.ModTime()
		cat.Items = append(cat.Items, model.CleanupItem{
			ID:           MakeItemID(model.CatAIModels, dir),
			CategoryID:   model.CatAIModels,
			Name:         "LM Studio models",
			Subtitle:     FriendlyPath(dir),
			Path:         dir,
			SizeBytes:    size,
			Safety:       model.SafetyReview,
			Action:       model.ActionTrashPath,
			Reason:       "Downloaded GGUF/MLX weights in LM Studio.",
			Recreation:   "Can be downloaded again inside LM Studio.",
			LastModified: &mod,
		})
	}

	return cat
}
