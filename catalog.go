package izapple2

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

/*
What a frontend needs to let the user build a machine: the models, the cards
with their parameters, the tracers and the disks embedded in the executable,
and the settings of a machine as a map with the names of the command line
flags. The maps are independent copies, the frontends can change them at will.
*/

// ModelInfo describes a preconfigured model
type ModelInfo struct {
	Name        string // Name to use with GetModelConfiguration or -model
	Description string
}

// ParamInfo describes a parameter of a card
type ParamInfo struct {
	Name         string
	Description  string
	DefaultValue string
}

// CardInfo describes a card that can be inserted in a slot
type CardInfo struct {
	ID          string // Name of the card in the configuration
	Name        string
	Description string
	RequiresIIe bool
	RequiresIIc bool        // It is a part of the Apple IIc, for its slots only
	OnlySlot    int         // The slot the card has to be in, 0 for any
	Params      []ParamInfo // The parameters of the card, and then the ones common to all of them
}

// TracerInfo describes a tracer
type TracerInfo struct {
	Name        string
	Description string
}

// EmptySlot is the name in the configuration of a slot without a card
const EmptySlot = noCardName

// GetModels returns the preconfigured models
func GetModels() ([]ModelInfo, error) {
	models, _, err := loadConfigurationModelsAndDefault()
	if err != nil {
		return nil, err
	}

	names := models.availableModels()
	infos := make([]ModelInfo, 0, len(names))
	for _, name := range names {
		config, err := models.get(name)
		if err != nil {
			return nil, err
		}
		infos = append(infos, ModelInfo{Name: name, Description: config.get(confName)})
	}
	return infos, nil
}

// GetModelConfiguration returns the settings of a model, given its name or the
// path to a .cfg file
func GetModelConfiguration(model string) (map[string]string, error) {
	models, _, err := loadConfigurationModelsAndDefault()
	if err != nil {
		return nil, err
	}

	// Merging makes a copy, and gives the defaults to the files without a parent
	config, err := models.get(model)
	if err != nil {
		return nil, err
	}
	base, err := models.get(baseConfiguration)
	if err != nil {
		return nil, err
	}
	config = mergeConfigs(base, config)
	config.set(confModel, model)

	err = expandSlotConfigurations(config)
	if err != nil {
		return nil, err
	}
	return config.data, nil
}

// GetCommandLineConfiguration returns the settings the command line asks for.
// It parses the flags, so it can be called only once.
func GetCommandLineConfiguration() (map[string]string, error) {
	config, err := getConfigurationFromCommandLine()
	if err != nil {
		return nil, err
	}
	return mergeConfigs(newConfiguration(), config).data, nil
}

// CreateAppleFromConfiguration builds a machine with the settings given, as
// returned by GetModelConfiguration or GetCommandLineConfiguration. Video,
// keyboard and speaker won't be defined.
func CreateAppleFromConfiguration(settings map[string]string) (*Apple2, error) {
	models, _, err := loadConfigurationModelsAndDefault()
	if err != nil {
		return nil, err
	}

	overrides := newConfiguration()
	for key, value := range settings {
		overrides.set(key, value)
	}
	config, err := models.getWithOverrides(baseConfiguration, overrides)
	if err != nil {
		return nil, err
	}

	err = expandSlotConfigurations(config)
	if err != nil {
		return nil, err
	}
	return configure(config)
}

// AddMediaToConfiguration changes the settings to start with the files given,
// assigned to the slots as the positional arguments of the command line
func AddMediaToConfiguration(settings map[string]string, filenames []string) error {
	config := configuration{data: settings}
	return processPositionalFilenames(&config, filenames)
}

// SaveConfiguration writes the settings to a .cfg file that can be used as a
// custom model from any folder
func SaveConfiguration(filename string, settings map[string]string) error {
	return os.WriteFile(filename, []byte(formatConfiguration(WithAbsolutePaths(settings))), 0644)
}

// WithAbsolutePaths returns the settings with the files relative to the current
// folder changed to have the full path, to use them later from another one
func WithAbsolutePaths(settings map[string]string) map[string]string {
	settings = maps.Clone(settings)
	for _, key := range []string{confRom, confCharRom, confTape, strings.ToLower(confSaveDir)} {
		if value, ok := settings[key]; ok {
			settings[key] = absolutePath(value)
		}
	}

	for slot := range 8 {
		key := fmt.Sprintf("s%v", slot)
		card, params := ParseSlotConfiguration(settings[key])
		changed := false
		for name, value := range params {
			if absolute := absolutePath(value); isPathParam(name) && absolute != value {
				params[name] = absolute
				changed = true
			}
		}
		if changed {
			settings[key] = FormatSlotConfiguration(card, params)
		}
	}
	return settings
}

func isPathParam(name string) bool {
	name = strings.TrimRight(name, "12345678")
	return slices.Contains([]string{"disk", "image", "slot", "rom", "charmap", "file", saveDirParamName}, name)
}

func absolutePath(path string) string {
	if path == "" || path == "none" || strings.HasPrefix(path, "<") || strings.HasPrefix(path, "~") ||
		isHTTPResource(path) || applyDiskAliases(path) != path {
		return path
	}
	absolute, err := filepath.Abs(normalizeFilename(path))
	if err != nil {
		return path
	}
	return absolute
}

func formatConfiguration(settings map[string]string) string {
	// The settings are complete, they do not need a parent. The others are
	// about a run of the emulator and not about the machine.
	skip := []string{confParent, confModel, confProfile, strings.ToLower(confShowConfig)}

	keys := make([]string, 0, len(settings))
	for key := range settings {
		if key != confName && !slices.Contains(skip, strings.ToLower(key)) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)

	oneLine := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
	var out strings.Builder
	fmt.Fprintf(&out, "%s: %s\n", confName, oneLine.Replace(settings[confName]))
	fmt.Fprintf(&out, "%s: %s\n", confParent, baseConfiguration)
	for _, key := range keys {
		fmt.Fprintf(&out, "%s: %s\n", key, oneLine.Replace(settings[key]))
	}
	return out.String()
}

// GetAvailableCards returns the cards that can be inserted in the slots, and the
// parts of the Apple IIc that are on them
func GetAvailableCards() []CardInfo {
	cards := make([]CardInfo, 0)
	for _, id := range availableCards() {
		builder := getCardFactory()[id]
		if builder.hide && !builder.requiresIIc {
			continue
		}

		card := CardInfo{
			ID:          id,
			Name:        builder.name,
			Description: builder.description,
			RequiresIIe: builder.requiresIIe,
			RequiresIIc: builder.requiresIIc,
			OnlySlot:    builder.onlySlot,
		}
		if builder.defaultParams != nil {
			for _, param := range *builder.defaultParams {
				card.Params = append(card.Params, newParamInfo(param))
			}
		}
		for _, param := range commonParams {
			card.Params = append(card.Params, newParamInfo(param))
		}
		cards = append(cards, card)
	}
	return cards
}

func newParamInfo(param paramSpec) ParamInfo {
	return ParamInfo{
		Name:         param.name,
		Description:  strings.TrimSpace(param.description),
		DefaultValue: param.defaultValue,
	}
}

// GetAvailableTracers returns the tracers that can be enabled
func GetAvailableTracers() []TracerInfo {
	tracers := make([]TracerInfo, 0)
	for _, name := range availableTracers() {
		tracers = append(tracers, TracerInfo{name, getTracerFactory()[name].description})
	}
	return tracers
}

// GetInternalMedia returns the disks embedded in the executable, with the name
// to load them
func GetInternalMedia() []string {
	extensions := []string{".dsk", ".do", ".po", ".nib", ".woz", ".2mg", ".hdv"}

	entries, err := internalFiles.ReadDir(strings.TrimSuffix(embedPrefix, "/"))
	if err != nil {
		return nil
	}
	media := make([]string, 0)
	for _, entry := range entries {
		if slices.Contains(extensions, strings.ToLower(filepath.Ext(entry.Name()))) {
			media = append(media, internalPrefix+entry.Name())
		}
	}
	return media
}

// IsDiskette returns whether a file is a diskette for a Disk II drive. The
// block devices, for a SmartPort card, are not.
func IsDiskette(filename string) bool {
	return classifyFile(filename)
}
