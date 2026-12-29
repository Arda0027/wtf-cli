package i18n

// Bundle holds localized UI strings for WTF-CLI.
type Bundle struct {
	BannerTitle    string
	Problem        string
	Cause          string
	Explanation    string
	Solution       string
	Command        string
	Alternatives   string
	Risk           string
	Confidence     string
	Assumptions    string
	Classification string
	Verification   string
	Analyzing      string
	PrivacyNotice  string
	CloudWarning   string
	ConfirmCloud   string
	ConfirmExec    string
	Aborted        string
	Copied         string
	InteractiveHdr string
	InteractiveTip string
	Goodbye        string
	SimulatedDemo  string
	AutopilotTitle string
	DoctorTitle    string
	HistoryTitle   string
	UnverifiedNote string
}

var bundles = map[string]Bundle{
	"en": {
		BannerTitle:    "WTF-CLI COPILOT",
		Problem:        "PROBLEM",
		Cause:          "ROOT CAUSE",
		Explanation:    "EXPLANATION",
		Solution:       "SUGGESTED SOLUTION",
		Command:        "COMMAND",
		Alternatives:   "ALTERNATIVE SOLUTIONS",
		Risk:           "RISK LEVEL",
		Confidence:     "CONFIDENCE",
		Assumptions:    "ASSUMPTIONS / MISSING INFO",
		Classification: "CLASSIFICATION",
		Verification:   "VERIFICATION",
		Analyzing:      "Analyzing terminal output...",
		PrivacyNotice:  "Privacy Shield redacted %d secret(s) before analysis.",
		CloudWarning:   "Cloud AI disclosure: sanitized error context will be sent to %s.",
		ConfirmCloud:   "Proceed with cloud AI request? [y/N]: ",
		ConfirmExec:    "Execute this command? [y]es / [c]opy / [N]o: ",
		Aborted:        "Cancelled. No command was executed.",
		Copied:         "Command copied to clipboard.",
		InteractiveHdr: "WTF-CLI Interactive Copilot",
		InteractiveTip: "Ask a question, paste an error, type '/model' to switch models, or 'exit' to quit.",
		Goodbye:        "Goodbye!",
		SimulatedDemo:  "SIMULATED DEMO — deterministic offline example (no live AI or system changes)",
		AutopilotTitle: "WTF AUTOPILOT",
		DoctorTitle:    "WTF DOCTOR",
		HistoryTitle:   "WTF HISTORY & STATS",
		UnverifiedNote: "Suggested fix has not been executed or verified yet.",
	},
	"tr": {
		BannerTitle:    "WTF-CLI COPILOT",
		Problem:        "SORUN",
		Cause:          "KÖK NEDEN",
		Explanation:    "AÇIKLAMA",
		Solution:       "ÖNERİLEN ÇÖZÜM",
		Command:        "KOMUT",
		Alternatives:   "ALTERNATİF ÇÖZÜMLER",
		Risk:           "RİSK SEVİYESİ",
		Confidence:     "GÜVEN",
		Assumptions:    "VARSAYIMLAR / EKSİK BİLGİ",
		Classification: "SINIFLANDIRMA",
		Verification:   "DOĞRULAMA",
		Analyzing:      "Terminal çıktısı analiz ediliyor...",
		PrivacyNotice:  "Gizlilik Kalkanı analiz öncesinde %d gizli veriyi maskeledi.",
		CloudWarning:   "Bulut AI bildirimi: maskelenmiş hata bağlamı %s adresine gönderilecek.",
		ConfirmCloud:   "Bulut AI isteğine devam edilsin mi? [y/N]: ",
		ConfirmExec:    "Bu komut çalıştırılsın mı? [y] Evet / [c] Kopyala / [N] Hayır: ",
		Aborted:        "İptal edildi. Hiçbir komut çalıştırılmadı.",
		Copied:         "Komut panoya kopyalandı.",
		InteractiveHdr: "WTF-CLI Etkileşimli Asistan",
		InteractiveTip: "Soru sorun, hata yapıştırın, model değiştirmek için '/model' veya çıkmak için 'exit' yazın.",
		Goodbye:        "Görüşmek üzere!",
		SimulatedDemo:  "SİMÜLASYON DEMOSU — deterministik çevrimdışı örnek (canlı AI veya sistem değişikliği yok)",
		AutopilotTitle: "WTF OTOPİLOT",
		DoctorTitle:    "WTF DOKTOR",
		HistoryTitle:   "WTF GEÇMİŞ VE İSTATİSTİKLER",
		UnverifiedNote: "Önerilen çözüm henüz çalıştırılmadı veya doğrulanmadı.",
	},
	"de": {
		BannerTitle:    "WTF-CLI COPILOT",
		Problem:        "PROBLEM",
		Cause:          "URSACHE",
		Explanation:    "ERKLÄRUNG",
		Solution:       "EMPFOHLENE LÖSUNG",
		Command:        "BEFEHL",
		Alternatives:   "ALTERNATIVEN",
		Risk:           "RISIKOSTUFE",
		Confidence:     "KONFIDENZ",
		Assumptions:    "ANNAHMEN / FEHLENDE INFOS",
		Classification: "KLASSIFIZIERUNG",
		Verification:   "VERIFIZIERUNG",
		Analyzing:      "Terminal-Ausgabe wird analysiert...",
		PrivacyNotice:  "Privacy Shield hat %d Geheimnis(se) vor der Analyse geschwärzt.",
		CloudWarning:   "Cloud-KI-Hinweis: Bereinigter Fehlerkontext wird an %s gesendet.",
		ConfirmCloud:   "Mit Cloud-KI-Anfrage fortfahren? [y/N]: ",
		ConfirmExec:    "Diesen Befehl ausführen? [y] Ja / [c] Kopieren / [N] Nein: ",
		Aborted:        "Abgebrochen. Kein Befehl wurde ausgeführt.",
		Copied:         "Befehl in die Zwischenablage kopiert.",
		InteractiveHdr: "WTF-CLI Interaktiver Copilot",
		InteractiveTip: "Stellen Sie eine Frage, fügen Sie einen Fehler ein oder tippen Sie 'exit'.",
		Goodbye:        "Auf Wiedersehen!",
		SimulatedDemo:  "SIMULIERTE DEMO — deterministisches Offline-Beispiel (keine Live-KI)",
		AutopilotTitle: "WTF AUTOPILOT",
		DoctorTitle:    "WTF DOKTOR",
		HistoryTitle:   "WTF VERLAUF & STATISTIK",
		UnverifiedNote: "Der vorgeschlagene Fix wurde noch nicht ausgeführt oder verifiziert.",
	},
	"es": {
		BannerTitle:    "WTF-CLI COPILOT",
		Problem:        "PROBLEMA",
		Cause:          "CAUSA RAÍZ",
		Explanation:    "EXPLICACIÓN",
		Solution:       "SOLUCIÓN SUGERIDA",
		Command:        "COMANDO",
		Alternatives:   "ALTERNATIVAS",
		Risk:           "NIVEL DE RIESGO",
		Confidence:     "CONFIANZA",
		Assumptions:    "SUPOSICIONES / INFO FALTANTE",
		Classification: "CLASIFICACIÓN",
		Verification:   "VERIFICACIÓN",
		Analyzing:      "Analizando la salida de la terminal...",
		PrivacyNotice:  "Privacy Shield redactó %d secreto(s) antes del análisis.",
		CloudWarning:   "Aviso de IA en la nube: el contexto sanitizado se enviará a %s.",
		ConfirmCloud:   "¿Continuar con la solicitud a la IA en la nube? [y/N]: ",
		ConfirmExec:    "¿Ejecutar este comando? [y] Sí / [c] Copiar / [N] No: ",
		Aborted:        "Cancelado. No se ejecutó ningún comando.",
		Copied:         "Comando copiado al portapapeles.",
		InteractiveHdr: "Copiloto Interactivo WTF-CLI",
		InteractiveTip: "Haz una pregunta, pega un error o escribe 'exit' para salir.",
		Goodbye:        "¡Hasta luego!",
		SimulatedDemo:  "DEMO SIMULADA — ejemplo determinista sin conexión (sin IA en vivo)",
		AutopilotTitle: "WTF AUTOPILOT",
		DoctorTitle:    "WTF DOCTOR",
		HistoryTitle:   "HISTORIAL Y ESTADÍSTICAS WTF",
		UnverifiedNote: "La solución sugerida aún no se ha ejecutado ni verificado.",
	},
	"fr": {
		BannerTitle:    "WTF-CLI COPILOT",
		Problem:        "PROBLÈME",
		Cause:          "CAUSE RACINE",
		Explanation:    "EXPLICATION",
		Solution:       "SOLUTION SUGGÉRÉE",
		Command:        "COMMANDE",
		Alternatives:   "ALTERNATIVES",
		Risk:           "NIVEAU DE RISQUE",
		Confidence:     "CONFIANCE",
		Assumptions:    "HYPOTHÈSES / INFOS MANQUANTES",
		Classification: "CLASSIFICATION",
		Verification:   "VÉRIFICATION",
		Analyzing:      "Analyse de la sortie du terminal...",
		PrivacyNotice:  "Privacy Shield a masqué %d secret(s) avant l'analyse.",
		CloudWarning:   "Avertissement IA cloud : le contexte nettoyé sera envoyé à %s.",
		ConfirmCloud:   "Continuer la requête vers l'IA cloud ? [y/N]: ",
		ConfirmExec:    "Exécuter cette commande ? [y] Oui / [c] Copier / [N] Non: ",
		Aborted:        "Annulé. Aucune commande n'a été exécutée.",
		Copied:         "Commande copiée dans le presse-papiers.",
		InteractiveHdr: "Copilote Interactif WTF-CLI",
		InteractiveTip: "Posez une question, collez une erreur ou tapez 'exit' pour quitter.",
		Goodbye:        "Au revoir !",
		SimulatedDemo:  "DÉMO SIMULÉE — exemple déterministe hors ligne (aucune IA en direct)",
		AutopilotTitle: "WTF AUTOPILOT",
		DoctorTitle:    "WTF DOCTOR",
		HistoryTitle:   "HISTORIQUE ET STATISTIQUES WTF",
		UnverifiedNote: "Le correctif suggéré n'a pas encore été exécuté ni vérifié.",
	},
}

// Get returns the localized bundle for a language code, defaulting to English.
func Get(lang string) Bundle {
	if b, ok := bundles[lang]; ok {
		return b
	}
	return bundles["en"]
}

// LanguageName returns the English name of a language code for AI system prompts.
func LanguageName(code string) string {
	switch code {
	case "tr":
		return "Turkish"
	case "de":
		return "German"
	case "es":
		return "Spanish"
	case "fr":
		return "French"
	default:
		return "English"
	}
}
