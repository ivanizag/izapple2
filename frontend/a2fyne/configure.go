package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/ivanizag/izapple2"
)

const defaultModel = "2enh"

// openConfiguration starts the machine of a .cfg file
func (u *ui) openConfiguration(path string) {
	settings, err := izapple2.GetModelConfiguration(path)
	if err != nil {
		u.showError("The configuration can't be opened", err)
		return
	}
	u.start(settings)
}

func (u *ui) saveConfiguration(win fyne.Window, settings map[string]string) {
	if settings == nil {
		return
	}
	u.chooseNewFile(win, "Save the configuration", "machine"+configFilter, func(path string) {
		save := func(path string) {
			if err := izapple2.SaveConfiguration(path, settings); err != nil {
				u.showError("The configuration can't be saved", err)
				return
			}
			u.showMessage("Configuration saved in " + path)
		}
		if strings.EqualFold(filepath.Ext(path), configFilter) {
			save(path)
			return
		}

		// Without the extension it could not be found later. The dialog has
		// already made an empty file with the other name.
		if info, err := os.Stat(path); err == nil && info.Size() == 0 {
			os.Remove(path)
		}
		path += configFilter
		if _, err := os.Stat(path); err == nil {
			u.showConfirm("Replace the file?", mediaTitle(path)+" already exists.", "Replace", func() { save(path) })
			return
		}
		save(path)
	})
}

// showGallery lets the user start one of the preconfigured machines
func (u *ui) showGallery() {
	models, err := izapple2.GetModels()
	if err != nil {
		u.showError("There are no machines", err)
		return
	}

	var d *dialog.CustomDialog
	selected := -1
	details := newInfoGrid()
	title := newTitle("Choose a machine")

	list := widget.NewList(
		func() int { return len(models) },
		func() fyne.CanvasObject {
			return container.NewBorder(nil, nil, widget.NewIcon(theme.ComputerIcon()), nil,
				container.New(&stackedLines{}, newTitle(""), newCaption("")))
		},
		func(id widget.ListItemID, object fyne.CanvasObject) {
			lines := object.(*fyne.Container).Objects[0].(*fyne.Container).Objects
			setText(lines[0].(*widget.Label), models[id].Description)
			setText(lines[1].(*widget.Label), models[id].Name)
		})

	start := widget.NewButtonWithIcon("Start", iconPower, nil)
	start.Importance = widget.HighImportance
	start.Disable()
	customize := widget.NewButtonWithIcon("Customize...", theme.SettingsIcon(), nil)
	customize.Disable()
	cancel := widget.NewButton("Cancel", func() { d.Hide() })

	settingsOf := func(id int) map[string]string {
		settings, err := izapple2.GetModelConfiguration(models[id].Name)
		if err != nil {
			u.showError("The machine can't be read", err)
			return nil
		}
		return settings
	}
	list.OnSelected = func(id widget.ListItemID) {
		selected = id
		settings := settingsOf(id)
		if settings == nil {
			return
		}
		setText(title, models[id].Description)
		details.update(describe(settings))
		start.Enable()
		customize.Enable()
	}
	start.OnTapped = func() {
		d.Hide()
		if settings := settingsOf(selected); settings != nil {
			u.start(settings)
		}
	}
	customize.OnTapped = func() {
		d.Hide()
		if settings := settingsOf(selected); settings != nil {
			u.editConfiguration(settings, 0)
		}
	}

	right := container.NewBorder(container.NewVBox(title, newRainbow(3)), nil, nil, nil,
		container.NewVScroll(container.New(&marginLayout{4, 8}, details.object)))
	split := container.NewHSplit(list, right)
	split.SetOffset(0.5)

	d = dialog.NewCustomWithoutButtons("Choose a machine", split, u.win)
	d.SetButtons([]fyne.CanvasObject{cancel, customize, start})
	d.Resize(u.largeDialog())
	u.showDialog(d)

	current := defaultModel
	if settings := u.currentSettings(); settings != nil {
		current = settings["model"]
	}
	if i := slices.IndexFunc(models, func(m izapple2.ModelInfo) bool { return m.Name == current }); i >= 0 {
		list.Select(i)
	}
}

// largeDialog returns the size for the dialogs that need as much as there is
func (u *ui) largeDialog() fyne.Size {
	size := u.win.Canvas().Size()
	return fyne.NewSize(min(size.Width*0.94, 940), min(size.Height*0.92, 660))
}

// stackedLines places two labels one over the other, closer than a box does
type stackedLines struct{}

func (l *stackedLines) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	objects[0].Resize(fyne.NewSize(size.Width, 24))
	objects[1].Move(fyne.NewPos(0, 18))
	objects[1].Resize(fyne.NewSize(size.Width, 22))
}

func (l *stackedLines) MinSize([]fyne.CanvasObject) fyne.Size { return fyne.NewSize(120, 42) }

// describe returns what a machine has, from its settings
func describe(settings map[string]string) []infoRow {
	rows := []infoRow{
		{"Board", boardNames[settings["board"]]},
		{"Processor", strings.ToUpper(settings["cpu"])},
	}
	if ram := settings["ramworks"]; ram != "none" && ram != "" {
		rows = append(rows, infoRow{"Extra RAM", ram + " KB"})
	}
	names := cardNames()
	for slot := range 8 {
		card, params := izapple2.ParseSlotConfiguration(settings[fmt.Sprintf("s%v", slot)])
		if card == izapple2.EmptySlot {
			continue
		}
		rows = append(rows, infoRow{fmt.Sprintf("Slot %v", slot), names[card]})
		for _, param := range slices.Sorted(maps.Keys(params)) {
			if isMediaParam(param) && params[param] != "" {
				rows = append(rows, infoRow{"", mediaTitle(params[param])})
			}
		}
	}
	return rows
}

func cardNames() map[string]string {
	names := map[string]string{}
	for _, card := range izapple2.GetAvailableCards() {
		names[card.ID] = card.Name
	}
	return names
}

func isMediaParam(name string) bool {
	return strings.HasPrefix(name, "disk") || strings.HasPrefix(name, "image") || name == "slot1" || name == "slot2"
}

func isROMParam(name string) bool {
	return name == "rom" || name == "charmap"
}

/*
configurator is the dialog to build a machine. It works on a copy of the
settings, that become a machine only when the user asks for it.
*/
type configurator struct {
	u        *ui
	settings map[string]string
	dialog   *dialog.CustomDialog
	tabs     *container.AppTabs

	machineTab *fyne.Container
	slotList   *widget.List
	slot       int
	slotForm   *fyne.Container
	otherTab   *fyne.Container
	cards      []izapple2.CardInfo
}

const (
	configureMachineTab = iota
	configureSlotsTab
)

func (u *ui) showConfigure() {
	u.showConfigureTab(configureMachineTab, 0)
}

func (u *ui) showConfigureSlot(slot int) {
	u.showConfigureTab(configureSlotsTab, slot)
}

func (u *ui) showConfigureTab(tab int, slot int) {
	settings := u.currentSettings()
	if settings == nil {
		var err error
		settings, err = izapple2.GetModelConfiguration(defaultModel)
		if err != nil {
			u.showError("There is no machine to configure", err)
			return
		}
	}
	c := u.editConfiguration(settings, slot)
	c.tabs.SelectIndex(tab)
}

func (u *ui) editConfiguration(settings map[string]string, slot int) *configurator {
	c := &configurator{u: u, settings: maps.Clone(settings), slot: slot, cards: izapple2.GetAvailableCards()}
	c.machineTab = container.NewStack()
	c.slotForm = container.NewStack()
	c.otherTab = container.NewStack()

	c.slotList = widget.NewList(
		func() int { return 8 },
		func() fyne.CanvasObject {
			number := canvas.NewText("0", color0)
			number.TextSize = 18
			number.TextStyle.Bold = true
			return container.NewBorder(nil, nil, container.NewCenter(container.NewGridWrap(fyne.NewSize(18, 24), number)), nil,
				container.New(&stackedLines{}, newTitle(""), newCaption("")))
		},
		func(id widget.ListItemID, object fyne.CanvasObject) {
			objects := object.(*fyne.Container).Objects
			number := objects[1].(*fyne.Container).Objects[0].(*fyne.Container).Objects[0].(*canvas.Text)
			number.Text = fmt.Sprint(id)
			number.Color = rgb(rainbow[id%len(rainbow)])
			number.Refresh()
			name, detail := c.describeSlot(id)
			lines := objects[0].(*fyne.Container).Objects
			setText(lines[0].(*widget.Label), name)
			setText(lines[1].(*widget.Label), detail)
		})
	c.slotList.OnSelected = func(id widget.ListItemID) {
		c.slot = id
		c.buildSlotForm()
	}

	slots := container.NewHSplit(c.slotList, c.slotForm)
	slots.SetOffset(0.36)
	c.tabs = container.NewAppTabs(
		container.NewTabItemWithIcon("Machine", theme.ComputerIcon(), c.machineTab),
		container.NewTabItemWithIcon("Slots", iconChip, slots),
		container.NewTabItemWithIcon("Saving, tape and tracing", iconTape, c.otherTab),
	)
	c.build()

	start := widget.NewButtonWithIcon("Restart with these settings", iconPower, func() {
		c.dialog.Hide()
		u.startThen(c.settings, func(err error) {
			if err == nil {
				return
			}
			// Back to the dialog, with everything as it was
			tab := c.tabs.SelectedIndex()
			again := u.editConfiguration(c.settings, c.slot)
			again.tabs.SelectIndex(tab)
			u.showError("The machine can't be started", err)
		})
	})
	start.Importance = widget.HighImportance
	c.dialog = dialog.NewCustomWithoutButtons("Configure the machine", c.tabs, u.win)
	c.dialog.SetButtons([]fyne.CanvasObject{
		widget.NewButton("Cancel", func() { c.dialog.Hide() }),
		widget.NewButtonWithIcon("Save as...", theme.DocumentSaveIcon(), func() { u.saveConfiguration(u.win, c.settings) }),
		start,
	})
	c.dialog.Resize(u.largeDialog())
	u.showDialog(c.dialog)
	return c
}

// build fills the dialog with the settings
func (c *configurator) build() {
	c.buildMachineTab()
	c.buildOtherTab()
	c.slotList.Refresh()
	c.slotList.UnselectAll()
	c.slotList.Select(c.slot)
}

func (c *configurator) card(id string) *izapple2.CardInfo {
	for i := range c.cards {
		if c.cards[i].ID == id {
			return &c.cards[i]
		}
	}
	return nil
}

// describeSlot returns the card of a slot and the disks it has
func (c *configurator) describeSlot(slot int) (string, string) {
	id, params := izapple2.ParseSlotConfiguration(c.settings[fmt.Sprintf("s%v", slot)])
	if id == izapple2.EmptySlot {
		return "Empty", ""
	}
	media := []string{}
	for _, param := range slices.Sorted(maps.Keys(params)) {
		if isMediaParam(param) && params[param] != "" {
			media = append(media, mediaTitle(params[param]))
		}
	}
	if card := c.card(id); card != nil {
		detail := strings.Join(media, ", ")
		if detail == "" {
			detail = card.Description
		}
		return card.Name, detail
	}
	return id, strings.Join(media, ", ")
}

// Fields. Each one writes its changes on the settings.

func (c *configurator) selectField(setting string, options []infoRow) fyne.CanvasObject {
	return c.selection(c.settings[setting], options, func(value string) { c.settings[setting] = value })
}

// selection returns a list with the names of the options, that are given with
// the value first. The value of now is added if it is not one of them.
func (c *configurator) selection(value string, options []infoRow, changed func(string)) *widget.Select {
	if !slices.ContainsFunc(options, func(o infoRow) bool { return o.name == value }) {
		options = append(options, infoRow{value, value})
	}
	list := widget.NewSelect(nil, nil)
	for _, option := range options {
		list.Options = append(list.Options, option.value)
		if option.name == value {
			list.Selected = option.value
		}
	}
	list.OnChanged = func(string) { changed(options[list.SelectedIndex()].name) }
	return list
}

func (c *configurator) checkField(setting string, label string) *widget.Check {
	check := widget.NewCheck(label, func(value bool) { c.settings[setting] = fmt.Sprint(value) })
	check.Checked = c.settings[setting] == "true"
	return check
}

// fileField returns an entry for a path, with a button to look for it. Folders
// have no extensions.
func (c *configurator) fileField(value string, placeholder string, extensions []string, changed func(string)) fyne.CanvasObject {
	entry := widget.NewEntry()
	entry.Text = value
	entry.SetPlaceHolder(placeholder)
	entry.OnChanged = changed

	buttons := container.NewHBox()
	if slices.Contains(extensions, ".dsk") {
		var more *widget.Button
		more = widget.NewButtonWithIcon("", theme.MoreVerticalIcon(), func() {
			menu := fyne.NewMenu("", c.u.mediaMenu(entry.SetText)...)
			widget.ShowPopUpMenuAtRelativePosition(menu, c.u.win.Canvas(), fyne.NewPos(0, more.Size().Height), more)
		})
		buttons.Add(more)
	}
	buttons.Add(widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() {
		if extensions == nil {
			c.u.chooseFolder(c.u.win, entry.SetText)
		} else {
			c.u.chooseFile(c.u.win, "Choose a file", extensions, entry.SetText)
		}
	}))
	return container.NewBorder(nil, nil, nil, buttons, entry)
}

// hinted adds an explanation under a field, on as many lines as it needs
func hinted(item *widget.FormItem, hint string) *widget.FormItem {
	label := widget.NewLabel(hint)
	label.Wrapping = fyne.TextWrapWord
	label.SizeName = theme.SizeNameCaptionText
	label.Importance = widget.LowImportance
	item.Widget = container.New(&fieldLayout{}, item.Widget, label)
	return item
}

// fieldLayout places a field and its explanation, close to it
type fieldLayout struct{}

func (l *fieldLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	height := objects[0].MinSize().Height
	objects[0].Resize(fyne.NewSize(size.Width, height))
	objects[1].Move(fyne.NewPos(0, height-3))
	objects[1].Resize(fyne.NewSize(size.Width, size.Height-height+3))
}

func (l *fieldLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	field, hint := objects[0].MinSize(), objects[1].MinSize()
	return fyne.NewSize(max(field.Width, hint.Width), field.Height+hint.Height-3)
}

// paramTitle returns the name of a parameter of a card for the user
func paramTitle(name string) string {
	for prefix, title := range map[string]string{"disk": "Drive ", "image": "Unit "} {
		if number, ok := strings.CutPrefix(name, prefix); ok && number != "" {
			return title + number
		}
	}
	if name == "savedir" {
		return "Save folder"
	}
	return capitalize(name)
}

func capitalize(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}

func scrolled(object fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVScroll(container.New(&marginLayout{10, 8}, object))
}

func (c *configurator) buildMachineTab() {
	models, _ := izapple2.GetModels()
	options := []infoRow{}
	for _, model := range models {
		options = append(options, infoRow{model.Name, model.Description})
	}
	model := c.selection(c.settings["model"], options, func(name string) {
		settings, err := izapple2.GetModelConfiguration(name)
		if err != nil {
			c.u.showError("The machine can't be read", err)
			return
		}
		c.settings = settings
		c.build()
	})

	name := widget.NewEntry()
	name.Text = c.settings["name"]
	name.OnChanged = func(text string) { c.settings["name"] = text }

	speedOptions := []infoRow{}
	for _, speed := range speeds {
		speedOptions = append(speedOptions, infoRow{speed.value, speed.name})
	}

	monitors := []infoRow{}
	for _, m := range screenModeNames {
		monitors = append(monitors, infoRow{m.setting, m.name})
	}

	c.machineTab.RemoveAll()
	c.machineTab.Add(scrolled(widget.NewForm(
		hinted(widget.NewFormItem("Start from", model), "Choosing another one replaces all the settings"),
		widget.NewFormItem("Name", name),
		widget.NewFormItem("Board", c.selection(c.settings["board"], []infoRow{
			{"2plus", boardNames["2plus"]}, {"2e", boardNames["2e"]}, {"2c", boardNames["2c"]},
			{"base64a", boardNames["base64a"]}, {"basis108", boardNames["basis108"]},
		}, c.setBoard)),
		widget.NewFormItem("Processor", c.selectField("cpu", []infoRow{
			{"6502", "6502"}, {"65c02", "65C02, of the enhanced Apple //e"},
		})),
		widget.NewFormItem("Speed", c.selectField("speed", speedOptions)),
		widget.NewFormItem("ROM", c.fileField(c.settings["rom"], "", romExtensions,
			func(value string) { c.settings["rom"] = value })),
		widget.NewFormItem("Characters", c.fileField(c.settings["charrom"], "", romExtensions,
			func(value string) { c.settings["charrom"] = value })),
		hinted(widget.NewFormItem("Extra RAM", c.selectField("ramworks", []infoRow{
			{"none", "None"}, {"64", "64 KB, the 80 columns card"}, {"128", "128 KB"}, {"256", "256 KB"}, {"512", "512 KB"},
			{"1024", "1 MB"}, {"3072", "3 MB"}, {"8192", "8 MB"}, {"16384", "16 MB"},
		})), "RAMWorks card on the auxiliary slot, for the Apple //e"),
		widget.NewFormItem("No Slot Clock", c.selectField("nsc", []infoRow{
			{"none", "None"}, {"main", "On the main ROM"}, {"1", "On the card in slot 1"}, {"2", "On the card in slot 2"},
			{"3", "On the card in slot 3"}, {"4", "On the card in slot 4"}, {"5", "On the card in slot 5"},
			{"6", "On the card in slot 6"}, {"7", "On the card in slot 7"},
		})),
		widget.NewFormItem("Monitor", c.selectField("screen", monitors)),
		widget.NewFormItem("Options", container.NewVBox(
			c.checkField("rgb", "RGB modes on the 80 columns card"),
			c.checkField("romx", "RomX"),
			c.checkField("forcecaps", "Force capital letters"),
			c.checkField("iic80columnswitch", "The 80/40 switch of the Apple IIc on 80 columns"),
			c.modCheck("four-colors", "Only four colors in high resolution, as the first Apple II"),
		)),
	)))
	c.machineTab.Refresh()
}

// setBoard changes the board and what is made for it: with the ROM of another one
// it does not work
func (c *configurator) setBoard(board string) {
	if board == c.settings["board"] {
		return
	}
	model := board
	if board == "2e" {
		model = defaultModel
	}
	settings, err := izapple2.GetModelConfiguration(model)
	if err != nil {
		c.u.showError("The board can't be changed", err)
		return
	}
	changes := []string{"rom", "charrom", "cpu", "ramworks", "rgb", "romx"}
	if board == "2c" || c.settings["board"] == "2c" {
		// The Apple IIc has no slots, its parts are not for the others
		changes = append(changes, "tape", "nsc")
		for slot := range 8 {
			changes = append(changes, fmt.Sprintf("s%v", slot))
		}
	}
	c.settings["board"] = board
	for _, setting := range changes {
		c.settings[setting] = settings[setting]
	}
	c.build()
}

func (c *configurator) modCheck(mod string, label string) fyne.CanvasObject {
	mods := splitList(c.settings["mods"])
	check := widget.NewCheck(label, func(value bool) {
		c.settings["mods"] = strings.Join(withElement(splitList(c.settings["mods"]), mod, value), ",")
	})
	check.Checked = slices.Contains(mods, mod)
	return check
}

// splitList returns the elements of a setting with several values
func splitList(value string) []string {
	list := []string{}
	for element := range strings.SplitSeq(value, ",") {
		element = strings.ToLower(strings.TrimSpace(element))
		if element != "" && element != "none" {
			list = append(list, element)
		}
	}
	return list
}

// withElement returns the list with or without an element
func withElement(list []string, element string, present bool) []string {
	list = slices.DeleteFunc(slices.Clone(list), func(other string) bool { return other == element })
	if present {
		list = append(list, element)
	}
	return list
}

// fits returns whether a card can be on the slot shown
func (c *configurator) fits(card izapple2.CardInfo) bool {
	if c.settings["board"] == "2c" {
		// Its parts are always there, only the memory can be added
		return card.ID == "iicmemory" && c.slot == 4
	}
	return !card.RequiresIIc && (!card.RequiresIIe || c.settings["board"] == "2e") &&
		(card.OnlySlot == 0 || card.OnlySlot == c.slot)
}

func (c *configurator) buildSlotForm() {
	key := fmt.Sprintf("s%v", c.slot)
	id, params := izapple2.ParseSlotConfiguration(c.settings[key])
	card := c.card(id)
	save := func() {
		c.settings[key] = izapple2.FormatSlotConfiguration(id, params)
		c.slotList.RefreshItem(c.slot)
	}

	options := []infoRow{{izapple2.EmptySlot, "Empty"}}
	for _, other := range c.cards {
		if other.ID == id || c.fits(other) {
			options = append(options, infoRow{other.ID, other.Name})
		}
	}
	slices.SortStableFunc(options[1:], func(a, b infoRow) int { return strings.Compare(a.value, b.value) })
	list := c.selection(id, options, func(value string) {
		c.settings[key] = value
		c.slotList.RefreshItem(c.slot)
		c.buildSlotForm()
	})

	content := container.NewVBox(widget.NewForm(widget.NewFormItem(fmt.Sprintf("Slot %v", c.slot), list)))
	if card != nil {
		description := widget.NewLabel(card.Description)
		description.Wrapping = fyne.TextWrapWord
		description.Importance = widget.LowImportance
		content.Add(description)

		form, debug := widget.NewForm(), container.NewVBox()
		for _, param := range card.Params {
			value, ok := params[param.Name]
			if !ok {
				value = param.DefaultValue
			}
			changed := func(value string) {
				params[param.Name] = value
				save()
			}
			switch {
			case strings.HasPrefix(param.Name, "trace") || param.Name == "panicss" || param.Name == "tracktracer":
				debug.Add(paramCheck(param.Description, value, changed))
			case param.DefaultValue == "true" || param.DefaultValue == "false":
				form.Append("", paramCheck(param.Description, value, changed))
			default:
				form.AppendItem(hinted(widget.NewFormItem(paramTitle(param.Name), c.paramField(param, value, changed)),
					capitalize(param.Description)))
			}
		}
		content.Add(form)
		content.Add(widget.NewAccordion(widget.NewAccordionItem("Messages for debugging, on the console", debug)))
	}

	c.slotForm.RemoveAll()
	c.slotForm.Add(scrolled(content))
	c.slotForm.Refresh()
}

func paramCheck(label string, value string, changed func(string)) fyne.CanvasObject {
	check := widget.NewCheck(label, func(value bool) { changed(fmt.Sprint(value)) })
	check.Checked = value == "true"
	return check
}

func (c *configurator) paramField(param izapple2.ParamInfo, value string, changed func(string)) fyne.CanvasObject {
	switch {
	case isMediaParam(param.Name):
		return c.fileField(value, "Empty", diskExtensions, changed)
	case isROMParam(param.Name):
		return c.fileField(value, param.DefaultValue, romExtensions, changed)
	case param.Name == "savedir":
		return c.fileField(value, "The one of the machine", nil, changed)
	}
	entry := widget.NewEntry()
	entry.Text = value
	entry.SetPlaceHolder(param.DefaultValue)
	entry.OnChanged = changed
	return entry
}

func (c *configurator) buildOtherTab() {
	orNoneChanged := func(setting string) func(string) {
		return func(value string) {
			if strings.TrimSpace(value) == "" {
				value = "none"
			}
			c.settings[setting] = value
		}
	}
	emptyNone := func(value string) string {
		if value == "none" {
			return ""
		}
		return value
	}

	tracers := container.NewVBox()
	enabled := splitList(c.settings["trace"])
	for _, tracer := range izapple2.GetAvailableTracers() {
		check := widget.NewCheck(tracer.Description, func(value bool) {
			list := withElement(splitList(c.settings["trace"]), tracer.Name, value)
			orNoneChanged("trace")(strings.Join(list, ","))
		})
		check.Checked = slices.Contains(enabled, tracer.Name)
		tracers.Add(check)
	}

	c.otherTab.RemoveAll()
	c.otherTab.Add(scrolled(container.NewVBox(
		widget.NewForm(
			hinted(widget.NewFormItem("Save folder", c.fileField(emptyNone(c.settings["savedir"]),
				"The changes go to the disk images", nil, orNoneChanged("savedir"))),
				"With a folder, what the software writes is kept there and the images are not modified"),
			hinted(widget.NewFormItem("Tape", c.fileField(emptyNone(c.settings["tape"]), "No tape",
				[]string{tapeExtension}, orNoneChanged("tape"))), "WAV recording for the cassette input"),
			hinted(widget.NewFormItem("Start time", c.startTimeField(emptyNone(c.settings["starttime"]), orNoneChanged("starttime"))),
				"Date and time for the clocks of the machine, to have the same results on every run"),
		),
		layout.NewSpacer(),
		newTitle("Tracers, with the output on the console"),
		tracers,
	)))
	c.otherTab.Refresh()
}

func (c *configurator) startTimeField(value string, changed func(string)) fyne.CanvasObject {
	entry := widget.NewEntry()
	entry.Text = value
	entry.SetPlaceHolder("The one of this computer, or like 1985-03-15T10:30:00")
	entry.OnChanged = changed
	return entry
}

// tracersFromSettings returns the tracers a machine starts with
func tracersFromSettings(settings map[string]string) []string {
	return splitList(settings["trace"])
}

func (u *ui) toggleTracer(name string) {
	m := u.machine
	if m == nil {
		return
	}
	tracers := withElement(u.tracers, name, !slices.Contains(u.tracers, name))
	m.do(func() {
		err := m.a.SetTracers(tracers)
		fyne.Do(func() {
			if err != nil {
				u.showError("The tracer can't be changed", err)
				return
			}
			u.tracers = tracers
			m.settings["trace"] = strings.Join(tracers, ",")
			if len(tracers) == 0 {
				m.settings["trace"] = "none"
			}
			u.refreshMenus()
			if slices.Contains(tracers, name) {
				u.showConsole()
			}
		})
	})
}

// printerFile returns the file with the output of the printer card, if any
func (u *ui) printerFile() string {
	if u.machine == nil {
		return ""
	}
	for slot := range 8 {
		card, params := izapple2.ParseSlotConfiguration(u.machine.settings[fmt.Sprintf("s%v", slot)])
		if card == "parallel" {
			name := params["file"]
			if name == "" {
				name = "printer.out"
			}
			if absolute, err := filepath.Abs(name); err == nil {
				name = absolute
			}
			return name
		}
	}
	return ""
}
