// Package i18n provides English and Spanish copy for the localized Umbra TUI (ADR 0033, ADR 0050).
package i18n

import "strings"

// Lang identifies the UI language ("en" or "es").
type Lang string

const (
	EN Lang = "en"
	ES Lang = "es"
)

// Detect resolves the language from UM_LANG, LC_ALL, LC_MESSAGES, or LANG.
func Detect(getenv func(string) string) Lang {
	for _, k := range []string{"UM_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.ToLower(strings.TrimSpace(getenv(k)))
		if v == "" {
			continue
		}
		if strings.HasPrefix(v, "es") {
			return ES
		}
		return EN
	}
	return EN
}

// Strings holds all TUI copy in one language.
type Strings struct {
	Tagline       string
	StepOf        string
	ModeTitle     string
	ModeLocked    string
	PersonalLabel string
	PersonalDesc  string
	WorkLabel     string
	WorkDesc      string
	ThemeTitle     string
	UmbraDesc      string
	VoidDesc       string
	LuxDesc        string
	PromptTitle    string
	EclipseDesc    string
	ZenDesc        string
	CapsuleDesc    string
	OrbitDesc      string
	ReviewTitle    string
	Applying      string
	DoneTitle     string
	HelpNav       string
	HelpReview    string
	HelpDone      string
	HelpRunning   string
	Stopping      string
	LoginRunning  string
	ReportFailed  string
	InstallTime   string
	StillToDo     string
	DoctorLine    string

	ModeLine        string
	DryRunLine      string
	Yes             string
	No              string
	UserTitle       string
	UserName        string
	UserPassword    string
	UserConfirm     string
	UserNameInvalid string
	PasswordEmpty   string
	PasswordMatch   string
	PasswordOneLine string
	ShellTitle      string
	ProfileTitle    string
	ProfileMinimal  string
	ProfileDefault  string
	ProfileFull     string
	ToolsTitle      string
	AIToolsTitle    string
	NoAITools       string
	SourcesTitle    string
	SourcesForms    string
	SourcesNone     string
	SourcesAgent    string
	SourcesInvalid  string
	AgentsTitle     string
	AgentsNow       string
	AgentsNowDesc   string
	AgentsLater     string
	AgentsLaterDesc string
	AgentsSkip      string
	AgentsSkipDesc  string
	OrchLater       string
	PromptLine      string
	PreparingPlan   string
	Starting        string
	AgentsJira      string
	AgentsEmail     string
	AgentsToken     string
	GHTitle         string
	GHDesc          string
	SudoTitle       string
	SudoDesc        string
	SudoPassword    string
	SudoEmpty       string
	SummaryProfile  string
	SummaryTools    string
	SummaryAI       string
	SummaryAgents   string
	NoChanges       string
	SaveFailed      string
	PlanFailed      string
	HelpTicks       string
	HelpText        string
	HelpSources     string
	HelpSudo        string

	WSLTitle        string
	WSLDesc         string
	HelpWSL         string
	DistroTitle     string
	DistroUbuntu     string
	DistroFedora     string
	DistroArch       string
	DistroPowerShell string
	DistroInstalled  string
	HelpDistro      string
	TerminalTitle   string
	TerminalLabel   string
	TerminalDesc    string
	WinReviewTitle  string
	WinSummary      string
	WinEnableWSL    string
	HelpWinReview   string
	WinApplying     string
	WinDoneTitle    string
	WinRestart      string
	WinStopped      string
	WinFailed       string
	WinFont         string
	WinHints        string

	// Redesign Section 7 keys (en / es).
	DistroInstalledAs   string
	DistroTargetTitle   string
	DistroTargetInto    string
	DistroTargetIntoDesc string
	DistroTargetNew     string
	DistroTargetNewDesc string
	DistroTargetWarn    string
	DistroNameTitle     string
	DistroNameTaken     string
	DistroNameSuggested string
	ToolsSummary        string
	ToolsLockedWork     string
	HandoffTitle        string
	HandoffDesc         string
	HandoffSecrets      string
	ResumeBanner        string
	RunSlow             string
}

// For returns the localized copy table for lang.
func For(lang Lang) Strings {
	if lang == ES {
		return Strings{
			Tagline:       "Oscuro por defecto. Preciso por diseño.",
			StepOf:        "Paso %d de %d",
			ModeTitle:     "Elige el Modo de este entorno",
			ModeLocked:    "Este entorno ya está en Modo %s. Para cambiarlo: umbra mode set personal|work",
			PersonalLabel: "personal",
			PersonalDesc:  "Entorno completo: todas las herramientas, cuentas personales y modelos locales.",
			WorkLabel:     "work",
			WorkDesc:      "Frontera estricta de trabajo: solo herramientas seguras, sin cuentas personales ni MCP externo.",
			ThemeTitle:    "Elige una variante de tema (vista previa en vivo)",
			UmbraDesc:     "Violeta profundo por defecto (#0E0B1A).",
			VoidDesc:      "Fondo más oscuro para terminales OLED (#07060D).",
			LuxDesc:       "Variante clara de alto contraste (#F7F5FE).",
			PromptTitle:   "Elige un estilo de prompt Starship",
			EclipseDesc:   "Cabina de 2 líneas con marco grueso (┏━ / ┗━).",
			ZenDesc:       "Minimalista, como Pure: ruta, git y duración; debajo, ❯.",
			CapsuleDesc:   "Cápsulas redondeadas con Nerd Font.",
			OrbitDesc:     "Una línea compacta con insignia [work]/[personal].",
			ReviewTitle:   "Revisión del plan determinista",
			Applying:      "Aplicando plan y verificando entorno...",
			DoneTitle:     "Umbra aplicado",
			HelpNav:       "↑/↓ mover · Enter continuar · Esc atrás · q salir",
			HelpReview:    "Enter guardar y continuar · d alterna la simulación · Esc atrás · q salir",
			HelpDone:      "Enter o q para salir",
			HelpRunning:   "Ctrl+C o q detienen la instalación",
			Stopping:      "Deteniendo… esperando a que termine el paso en curso",
			LoginRunning:  "Inicio de sesión en curso: %s",
			ReportFailed:  "Umbra terminó con fallos",
			InstallTime:   "Tiempo de instalación: %.1fs",
			StillToDo:     "Pendiente",
			DoctorLine:    "Doctor (Modo %s): %d ok, %d avisos, %d fallos",

			ModeLine:        "Modo: %s",
			DryRunLine:      "Simulación (dry-run): %s",
			Yes:             "sí",
			No:              "no",
			UserTitle:       "Crea el usuario de Linux para este entorno",
			UserName:        "Nombre de usuario",
			UserPassword:    "Contraseña",
			UserConfirm:     "Repite la contraseña",
			UserNameInvalid: "Nombre de usuario no válido: %v",
			PasswordEmpty:   "La contraseña no puede estar vacía.",
			PasswordMatch:   "Las contraseñas no coinciden. Escríbelas de nuevo.",
			PasswordOneLine: "La contraseña debe ser una sola línea.",
			ShellTitle:      "Elige tu shell de inicio de sesión",
			ProfileTitle:    "Elige un perfil de herramientas",
			ProfileMinimal:  "Lo esencial para trabajar en la terminal.",
			ProfileDefault:  "Lo recomendado: el día a día completo.",
			ProfileFull:     "Todo el catálogo, incluidas las herramientas pesadas.",
			ToolsTitle:      "Herramientas (marca o desmarca respecto al perfil)",
			AIToolsTitle:    "CLIs de IA a instalar",
			NoAITools:       "No hay CLIs de IA disponibles en este Modo.",
			SourcesTitle:    "Archivos .md de instrucciones para tus agentes",
			SourcesForms:    "Formas: URL https, ruta local, gist:<id> o repo:<propietario>/<repo>/<ruta>",
			SourcesNone:     "Sin fuentes todavía. Enter con la línea vacía continúa.",
			SourcesAgent:    "Agente",
			SourcesInvalid:  "Fuente no válida: usa una URL https, una ruta local, gist:<id> o repo:<propietario>/<repo>/<ruta>.",
			AgentsTitle:     "Agentes",
			AgentsNow:       "Configurar y sincronizar el Orchestrator ahora",
			AgentsNowDesc:   "Ejecuta uv sync y comprueba la instalación. Las credenciales de JIRA son opcionales.",
			AgentsLater:     "Instalar ahora, sincronizar y configurar después",
			AgentsLaterDesc: "Copia los archivos y no espera nada más; el informe final da los comandos.",
			AgentsSkip:      "Omitir el Orchestrator",
			AgentsSkipDesc:  "Se puede añadir más tarde con umbra setup.",
			OrchLater:       "después",
			PromptLine:      "Estilo de prompt: %s",
			PreparingPlan:   "Preparando el plan…",
			Starting:        "Iniciando…",
			AgentsJira:      "Credenciales de JIRA (opcionales: deja vacío para omitir)",
			AgentsEmail:     "Correo de JIRA",
			AgentsToken:     "Token de JIRA",
			GHTitle:         "Iniciar sesión en GitHub (gh)",
			GHDesc:          "Necesario para las fuentes privadas gist: y repo:.",
			SudoTitle:       "Contraseña de sudo",
			SudoDesc:        "El plan instala paquetes o cambia el shell de inicio: hace falta sudo.",
			SudoPassword:    "Contraseña de sudo",
			SudoEmpty:       "Escribe la contraseña de sudo.",
			SummaryProfile:  "Perfil %s · shell %s · tema %s",
			SummaryTools:    "Herramientas: %d añadidas y %d quitadas respecto al perfil",
			SummaryAI:       "CLIs de IA: %s · fuentes .md: %d",
			SummaryAgents:   "Orchestrator: %s · inicios de sesión: %s",
			NoChanges:       "Sin cambios respecto a la última ejecución.",
			SaveFailed:      "No se pudo guardar el manifiesto: %v",
			PlanFailed:      "No se pudo calcular el plan: %v",
			HelpTicks:       "↑/↓ mover · Espacio marcar · Enter continuar · Esc atrás · q salir",
			HelpText:        "Enter siguiente · Shift+Tab o Esc atrás · Ctrl+C salir",
			HelpSources:     "Enter añade o continúa · Tab cambia de agente · Ctrl+X quita la última · Esc atrás",
			HelpSudo:        "Enter confirma · Esc atrás · Ctrl+C salir",

			WSLTitle:        "Activar WSL",
			WSLDesc:         "WSL está desactivado. Activarlo pide permisos de administrador (un aviso de Windows) y reiniciar Windows; Umbra continúa cuando vuelvas a iniciar sesión.",
			HelpWSL:         "Enter activa WSL · q salir",
			DistroTitle:      "Elige tu entorno (WSL o PowerShell 7)",
			DistroUbuntu:     "Ubuntu LTS: la más común",
			DistroFedora:     "Fedora: reciente y cercana a upstream",
			DistroArch:       "Arch: rolling, mínima",
			DistroPowerShell: "PowerShell 7: Windows nativo, <200 ms",
			DistroInstalled:  "instalada: se usa",
			HelpDistro:      "←/→ mover · Enter continuar · Esc atrás · q salir",
			TerminalTitle:   "Configurar Windows Terminal",
			TerminalLabel:   "fuente y perfil",
			TerminalDesc:    "Instala la Nerd Font y un perfil Umbra para la distro en Windows Terminal, con el tema elegido.",
			WinReviewTitle:  "Revisa tus respuestas",
			WinSummary:      "Distro %s · tema %s · fuente y perfil de terminal: %s",
			WinEnableWSL:    "Primero se activa WSL: un aviso de Windows y después un reinicio.",
			HelpWinReview:   "Enter empezar · Esc atrás · q salir",
			WinApplying:     "Preparando Windows...",
			WinDoneTitle:    "Windows está listo: Umbra continúa en %s",
			WinRestart:      "Reinicia Windows; Umbra continúa cuando inicies sesión.",
			WinStopped:      "Detenido: Windows está listo, pero la configuración de Linux no se inició. Ejecuta umbra setup para continuar.",
			WinFailed:       "La preparación de Windows falló",
			WinFont:         "Fuente del terminal: %s",
			WinHints:        "Umbra no cambió la configuración de Windows Terminal; para ver el esquema y la fuente de Umbra:",

			DistroInstalledAs:    "%s está instalada como %s. Después: instalar en ella o crear una nueva.",
			DistroTargetTitle:    "%s ya está instalada como %s",
			DistroTargetInto:     "Instalar en %s",
			DistroTargetIntoDesc: "Usa la distro que tienes. Umbra la cambia en su sitio.",
			DistroTargetNew:      "Crear una distro %s nueva",
			DistroTargetNewDesc:  "Una %s limpia junto a %s. Le pones nombre después.",
			DistroTargetWarn:     "Umbra no puede deshacer cambios dentro de %s. Haz una copia antes:",
			DistroNameTitle:      "Ponle nombre a la nueva distro %s",
			DistroNameTaken:      "%s ya existe. Elige otro nombre, o Esc para instalar en ella.",
			DistroNameSuggested:  "Sugerido %s · Tab para usarlo",
			ToolsSummary:         "%d de %d · +%d −%d frente al perfil",
			ToolsLockedWork:      "Bloqueado en modo work.",
			HandoffTitle:         "Pasando a Linux",
			HandoffDesc:          "Windows está listo. Umbra continúa dentro de %s, en esta misma ventana.",
			HandoffSecrets:       "Contraseñas y tokens: nunca se pasan. Linux los pide una vez.",
			ResumeBanner:         "Continuado desde la configuración de Windows.",
			RunSlow:              "%s va lento en esta red (%s hasta ahora). No pasa nada; sigue.",
		}
	}
	return Strings{
		Tagline:       "Dark by default. Sharp by design.",
		StepOf:        "Step %d of %d",
		ModeTitle:     "Choose this environment's Mode",
		ModeLocked:    "This environment is in %s Mode. To change it: umbra mode set personal|work",
		PersonalLabel: "personal",
		PersonalDesc:  "Full environment: all tools, personal accounts, and local models.",
		WorkLabel:     "work",
		WorkDesc:      "Strict work boundary: work-safe tools only, no personal accounts or external MCP.",
		ThemeTitle:    "Choose a theme variant (live preview)",
		UmbraDesc:     "Deep violet dark default (#0E0B1A).",
		VoidDesc:      "Darkest background for OLED terminals (#07060D).",
		LuxDesc:       "High-contrast light variant (#F7F5FE).",
		PromptTitle:   "Choose a Starship prompt style",
		EclipseDesc:   "Heavy 2-line cockpit frame (┏━ / ┗━).",
		ZenDesc:       "Minimal, like Pure: path, git and duration, then ❯.",
		CapsuleDesc:   "Rounded pill badges with Nerd Font glyphs.",
		OrbitDesc:     "Single-line high-density with [work]/[personal] badge.",
		ReviewTitle:   "Deterministic plan review",
		Applying:      "Applying plan and running doctor...",
		DoneTitle:     "Umbra applied",
		HelpNav:       "↑/↓ move · Enter continue · Esc back · q quit",
		HelpReview:    "Enter save and continue · d toggle the dry run · Esc back · q quit",
		HelpDone:      "Enter or q to exit",
		HelpRunning:   "Ctrl+C or q stops the setup",
		Stopping:      "Stopping… waiting for the current step to finish",
		LoginRunning:  "Login in progress: %s",
		ReportFailed:  "Umbra finished with failures",
		InstallTime:   "Install time: %.1fs",
		StillToDo:     "Still to do",
		DoctorLine:    "Doctor (%s Mode): %d pass, %d warn, %d fail",

		ModeLine:        "Mode: %s",
		DryRunLine:      "Dry run: %s",
		Yes:             "yes",
		No:              "no",
		UserTitle:       "Create the Linux user for this environment",
		UserName:        "User name",
		UserPassword:    "Password",
		UserConfirm:     "Repeat the password",
		UserNameInvalid: "Invalid user name: %v",
		PasswordEmpty:   "The password cannot be empty.",
		PasswordMatch:   "The passwords do not match. Type both again.",
		PasswordOneLine: "The password must be one line.",
		ShellTitle:      "Choose your login shell",
		ProfileTitle:    "Choose a tool profile",
		ProfileMinimal:  "The essentials for working in the terminal.",
		ProfileDefault:  "The recommended everyday set.",
		ProfileFull:     "The whole catalog, heavy tools included.",
		ToolsTitle:      "Tools (tick or untick against the profile)",
		AIToolsTitle:    "AI CLIs to install",
		NoAITools:       "No AI CLIs are available in this Mode.",
		SourcesTitle:    "Instruction .md files for your agents",
		SourcesForms:    "Forms: https URL, local path, gist:<id> or repo:<owner>/<repo>/<path>",
		SourcesNone:     "No sources yet. Enter on an empty line continues.",
		SourcesAgent:    "Agent",
		SourcesInvalid:  "Not a valid source: use an https URL, a local path, gist:<id> or repo:<owner>/<repo>/<path>.",
		AgentsTitle:     "Agents",
		AgentsNow:       "Set up and sync the Orchestrator now",
		AgentsNowDesc:   "Runs uv sync and checks the install. JIRA credentials are optional.",
		AgentsLater:     "Install now, sync and configure later",
		AgentsLaterDesc: "Copies its files and waits for nothing else; the final report gives the commands.",
		AgentsSkip:      "Skip the Orchestrator",
		AgentsSkipDesc:  "You can add it later with umbra setup.",
		OrchLater:       "later",
		PromptLine:      "Prompt: %s",
		PreparingPlan:   "Preparing plan…",
		Starting:        "Starting…",
		AgentsJira:      "JIRA credentials (optional: leave empty to skip)",
		AgentsEmail:     "JIRA email",
		AgentsToken:     "JIRA token",
		GHTitle:         "Sign in to GitHub (gh)",
		GHDesc:          "Needed for the private gist: and repo: sources.",
		SudoTitle:       "sudo password",
		SudoDesc:        "The plan installs packages or changes the login shell: it needs sudo.",
		SudoPassword:    "sudo password",
		SudoEmpty:       "Enter the sudo password.",
		SummaryProfile:  "Profile %s · shell %s · theme %s",
		SummaryTools:    "Tools: %d added and %d removed against the profile",
		SummaryAI:       "AI CLIs: %s · .md sources: %d",
		SummaryAgents:   "Orchestrator: %s · logins: %s",
		NoChanges:       "No changes since the last run.",
		SaveFailed:      "Could not save the manifest: %v",
		PlanFailed:      "Could not compute the plan: %v",
		HelpTicks:       "↑/↓ move · Space tick · Enter continue · Esc back · q quit",
		HelpText:        "Enter next · Shift+Tab or Esc back · Ctrl+C quit",
		HelpSources:     "Enter adds or continues · Tab switches agent · Ctrl+X drops the last · Esc back",
		HelpSudo:        "Enter confirms · Esc back · Ctrl+C quit",

		WSLTitle:        "Enable WSL",
		WSLDesc:         "WSL is off. Enabling it asks for administrator rights (a Windows prompt) and a restart of Windows; Umbra continues after you log in.",
		HelpWSL:         "Enter enable WSL · q quit",
		DistroTitle:      "Choose your target (WSL Linux or PowerShell 7)",
		DistroUbuntu:     "Ubuntu LTS: the most common",
		DistroFedora:     "Fedora: recent and upstream",
		DistroArch:       "Arch: rolling, minimal",
		DistroPowerShell: "PowerShell 7: native Windows, <200 ms",
		DistroInstalled:  "installed: use it",
		HelpDistro:      "←/→ move · Enter continue · Esc back · q quit",
		TerminalTitle:   "Set up Windows Terminal",
		TerminalLabel:   "font and profile",
		TerminalDesc:    "Install the Nerd Font and an Umbra profile for the distro in Windows Terminal, in the chosen theme.",
		WinReviewTitle:  "Review your answers",
		WinSummary:      "Distro %s · theme %s · terminal font and profile: %s",
		WinEnableWSL:    "WSL is enabled first: a Windows prompt, then a restart.",
		HelpWinReview:   "Enter start · Esc back · q quit",
		WinApplying:     "Setting up Windows...",
		WinDoneTitle:    "Windows is ready: Umbra continues in %s",
		WinRestart:      "Restart Windows; Umbra continues after you log in.",
		WinStopped:      "Stopped: Windows is ready, but the Linux setup was not started. Run umbra setup to continue.",
		WinFailed:       "Windows setup failed",
		WinFont:         "Terminal font: %s",
		WinHints:        "Umbra did not change your Windows Terminal settings; to see the Umbra scheme and font:",

		DistroInstalledAs:    "%s is installed as %s. Next: install into it, or create a new one.",
		DistroTargetTitle:    "%s is already installed as %s",
		DistroTargetInto:     "Install into %s",
		DistroTargetIntoDesc: "Use the distro you have. Umbra changes it in place.",
		DistroTargetNew:      "Create a new %s distro",
		DistroTargetNewDesc:  "A clean %s next to %s. You name it next.",
		DistroTargetWarn:     "Umbra can't undo changes inside %s. Back up first:",
		DistroNameTitle:      "Name the new %s distro",
		DistroNameTaken:      "%s already exists. Pick another name, or esc to install into it.",
		DistroNameSuggested:  "Suggested %s · tab to use it",
		ToolsSummary:         "%d of %d · +%d −%d vs default",
		ToolsLockedWork:      "Locked in work mode.",
		HandoffTitle:         "Handing off to Linux",
		HandoffDesc:          "Windows is ready. Umbra continues inside %s, in this same window.",
		HandoffSecrets:       "Passwords and tokens: never carried. Linux asks for them, once.",
		ResumeBanner:         "Resumed from Windows setup.",
		RunSlow:              "%s is slow on this network (%s so far). Nothing is wrong; it keeps going.",
	}
}
