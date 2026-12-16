package gui

import "fmt"

// elevatedNotice is what a launch says when the agentferry already running on
// its config runs as administrator (elevated_windows.go): Windows keeps a
// program that isn't elevated from handing its launch to that one, so the launch
// would end with nothing shown (柒拾 on Discord). It names the tray
// menu's own Quit item, in the reader's language.
func elevatedNotice(lang string) (title, body string) {
	t, ok := elevatedWords[lang]
	if !ok {
		lang = "en"
		t = elevatedWords[lang]
	}
	return t[0], fmt.Sprintf(t[1], trayText(lang, "Quit agentferry"))
}

var elevatedWords = map[string][2]string{
	"en": {"agentferry is running as administrator",
		"agentferry is already running as administrator, so Windows won't let it be opened from here.\r\n\r\n" +
			"Right-click the agentferry icon in the taskbar's notification area, choose \"%s\", then open agentferry again. " +
			"It doesn't need to run as administrator."},
	"zh": {"agentferry 正以管理员身份运行",
		"已经有一个 agentferry 以管理员身份在运行，Windows 不允许从这里打开它。\r\n\r\n" +
			"请右键点击任务栏通知区域里的 agentferry 图标，选「%s」，然后再打开 agentferry。" +
			"agentferry 不需要以管理员身份运行。"},
	"zh-TW": {"agentferry 正以系統管理員身分執行",
		"已經有一個 agentferry 以系統管理員身分在執行，Windows 不允許從這裡開啟它。\r\n\r\n" +
			"請在工作列通知區域的 agentferry 圖示上按右鍵，選「%s」，然後再開啟 agentferry。" +
			"agentferry 不需要以系統管理員身分執行。"},
	"ja": {"agentferry は管理者として実行中です",
		"agentferry はすでに管理者として実行されているため、Windows はここから開くことを許可しません。\r\n\r\n" +
			"タスクバーの通知領域にある agentferry のアイコンを右クリックして「%s」を選び、もう一度 agentferry を開いてください。" +
			"agentferry を管理者として実行する必要はありません。"},
	"de": {"agentferry läuft als Administrator",
		"agentferry läuft bereits als Administrator, deshalb lässt Windows es von hier aus nicht öffnen.\r\n\r\n" +
			"Klicke im Infobereich der Taskleiste mit der rechten Maustaste auf das agentferry-Symbol, wähle „%s“ und öffne agentferry dann erneut. " +
			"agentferry muss nicht als Administrator laufen."},
	"ko": {"agentferry가 관리자 권한으로 실행 중",
		"agentferry가 이미 관리자 권한으로 실행 중이어서 Windows가 여기서 열 수 없게 막아요.\r\n\r\n" +
			"작업 표시줄 알림 영역에 있는 agentferry 아이콘을 마우스 오른쪽 버튼으로 클릭하고 \"%s\" 항목을 선택한 다음 agentferry를 다시 열어 주세요. " +
			"agentferry는 관리자 권한으로 실행할 필요가 없어요."},
}
