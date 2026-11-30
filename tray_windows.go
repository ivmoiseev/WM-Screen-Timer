package main

import (
	"encoding/base64"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"unicode/utf16"
)

func runTray(base string, exit func()) {
	rawLocales, _ := assets.ReadFile("web/locales.json")
	var locales map[string]struct {
		Messages struct {
			Panel  string `json:"panel"`
			Screen string `json:"screen"`
			Quit   string `json:"quit"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rawLocales, &locales); err != nil {
		log.Printf("Tray translations: %v", err)
	}
	labels, _ := json.Marshal(locales)
	script := `
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
$icon = New-Object System.Windows.Forms.NotifyIcon
$appIcon = [System.Drawing.Icon]::ExtractAssociatedIcon((Get-Process -Id ` + strconv.Itoa(os.Getpid()) + `).Path)
$icon.Icon = $appIcon
$icon.Text = 'WM Screen Timer'
$labels = ConvertFrom-Json @'
` + string(labels) + `
'@
$language = [System.Globalization.CultureInfo]::CurrentUICulture.TwoLetterISOLanguageName
$locale = if ($labels -and $labels.PSObject.Properties[$language]) { $labels.$language } elseif ($labels) { $labels.en }
$menu = New-Object System.Windows.Forms.ContextMenuStrip
$panel = $menu.Items.Add($(if ($locale) { $locale.Messages.Panel } else { 'Control panel' }))
$screen = $menu.Items.Add($(if ($locale) { $locale.Messages.Screen } else { 'Speaker display' }))
$quit = $menu.Items.Add($(if ($locale) { $locale.Messages.Quit } else { 'Quit' }))
$panel.add_Click({ Start-Process '` + base + `/' })
$screen.add_Click({ Start-Process '` + base + `/screen' })
$icon.add_DoubleClick({ Start-Process '` + base + `/' })
$quit.add_Click({ [System.Windows.Forms.Application]::Exit() })
$watch = New-Object System.Windows.Forms.Timer
$watch.Interval = 1000
$watch.add_Tick({
 if (!(Get-Process -Id ` + strconv.Itoa(os.Getpid()) + ` -ErrorAction SilentlyContinue)) {
  [System.Windows.Forms.Application]::Exit()
 }
})
$icon.ContextMenuStrip = $menu
$icon.Visible = $true
$watch.Start()
try { [System.Windows.Forms.Application]::Run() }
finally { $watch.Dispose(); $icon.Dispose(); $appIcon.Dispose(); $menu.Dispose() }
`
	units := utf16.Encode([]rune(script))
	encoded := make([]byte, len(units)*2)
	for i, unit := range units {
		encoded[2*i], encoded[2*i+1] = byte(unit), byte(unit>>8)
	}
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(path, "-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(encoded))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if output, err := cmd.CombinedOutput(); err != nil {
		log.Printf("Tray stopped: %v %s", err, output)
		showStartupError("Не удалось запустить значок в трее. Таймер работает. Откройте панель управления в браузере: " + base + "/")
		return
	}
	exit()
}
