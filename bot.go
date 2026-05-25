package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"regexp"
	//"reflect"
	"encoding/json"
	"log"
	"time"
	"net/http"
	"io"
	"strconv"

	maxbot "github.com/max-messenger/max-bot-api-client-go"
	"github.com/max-messenger/max-bot-api-client-go/schemes"

	_ "github.com/mattn/go-sqlite3"
)

//========глобальные переменные
var db *sql.DB //база данных

var userStates = make(map[int64]string)
var urlRegex = regexp.MustCompile(`(?i)https?://\S+|www\.\S+`)


var botMsgs = make(map[int64]string) // chatID -> botMid

var api *maxbot.Api

const ADMIN_ID int64 = 39453994 // твой ID 39453994
const SUPPORT_URL = "https://max.ru/u/f9LHodD0cOKiKzr7C6wGuyRkZ-dyLuqHqXoQ1IxbhnV0yhJ9DLfhXrjZIfw"
func isAdmin(userID int64) bool {
	return userID == ADMIN_ID
}




func init() {
	token := "f9LHodD0cOKlO4MA5msJpXBPZ4i8lAhAZ_WRcXMQSXcwVj-4jNK_Ngs2cUPae_oavZnuXxnWOqoXFNXC7HZI"

	var err error
	api, err = maxbot.New(token, maxbot.WithDebugMode())
	if err != nil {
		log.Fatal(err)
	}
}

//==============================
// Функция фильтрации
//===============================
//1
func webhookHandler(w http.ResponseWriter, r *http.Request) {

	fmt.Println("🔥 REQUEST:", r.URL.Path)

	body, _ := io.ReadAll(r.Body)
	fmt.Println("🔥 WEBHOOK:", string(body))

	var upd map[string]interface{}
	_ = json.Unmarshal(body, &upd)

	updateType, _ := upd["update_type"].(string)

	fmt.Println("📦 UPDATE TYPE:", updateType)



	// =========================
	// CALLBACKS
	// =========================
	if updateType == "message_callback" {

		callback := upd["callback"].(map[string]interface{})
		payload, _ := callback["payload"].(string)
        
		message := upd["message"].(map[string]interface{})
		recipient := message["recipient"].(map[string]interface{})

		adminChatID := int64(recipient["chat_id"].(float64))

		callbackUser := callback["user"].(map[string]interface{})
		userID := int64(callbackUser["user_id"].(float64))

		chatID := adminChatID
		
		ctx := r.Context()

		switch {

		case payload == "start":
			sendWelcome(api, adminChatID, userID)

		case payload == "admin_panel":
			sendAdminPanel(adminChatID)

		case payload == "admin_chats":
			sendChatsList(adminChatID, userID)
			w.WriteHeader(200)
			return

		case payload == "my_chats":
			sendUserChats(chatID, userID)
			w.WriteHeader(200)
			return
			
		case payload == "admin_words":
			sendWordsList(adminChatID)
			w.WriteHeader(200)
			return
			
		case payload == "admin_add_word":

			fmt.Println("ADD WORD BUTTON")

			setUserState(userID, "await_word_add")

			fmt.Println("STATE SET:", getUserState(userID))

			api.Messages.Send(
				context.Background(),
				maxbot.NewMessage().
					SetChat(adminChatID).
					SetText("✍️ Введите слово для добавления"),
			)

			w.WriteHeader(200)
			return

		case payload == "add_chat":
			kb := api.Messages.NewKeyboardBuilder()
			kb.AddRow().AddCallback("💬 Мои чаты", schemes.POSITIVE, "my_chats")

			api.Messages.Send(
				context.Background(),
				maxbot.NewMessage().
					SetChat(adminChatID).
					SetFormat("html").
					SetText(
						"👥 <b>Как добавить бота в чат</b>\n\n" +
							"1. Откройте нужный чат\n" +
							"2. Добавьте бота в участники\n" +
							"3. Выдайте права администратора\n" +
							"4. Отправить любое сообщение\n" +
							"5. Бот автоматически появится в панели\n💬 Мои чаты",
					).
					AddKeyboard(kb),
			)

			w.WriteHeader(200)
			return
			
			
case payload == "enable_all_my_mods":

	_, err := db.Exec(`
		UPDATE chats
		SET mod_enabled = 1
		WHERE owner_id = ?
	`, userID)

	if err != nil {
		fmt.Println("ENABLE ALL ERROR:", err)
	}

	api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(chatID).
			SetText("🟢 Модерация включена во всех чатах"),
	)

	sendUserChats(chatID, userID)

	w.WriteHeader(200)
	return

case payload == "disable_all_my_mods":

	_, err := db.Exec(`
		UPDATE chats
		SET mod_enabled = 0
		WHERE owner_id = ?
	`, userID)

	if err != nil {
		fmt.Println("DISABLE ALL ERROR:", err)
	}

	// очистка мутов
	_, _ = db.Exec(`
		DELETE FROM chat_mutes
		WHERE chat_id IN (
			SELECT chat_id
			FROM chats
			WHERE owner_id = ?
		)
	`, userID)

	api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(chatID).
			SetText("🔴 Модерация выключена во всех чатах"),
	)

	sendUserChats(chatID, userID)

	w.WriteHeader(200)
	return
			
			
			
			
		case strings.HasPrefix(payload, "delete_word:"):

			parts := strings.Split(payload, ":")
			id, _ := strconv.ParseInt(parts[1], 10, 64)

			fmt.Println("DELETE WORD ID:", id)

			_, err := db.Exec(`
				DELETE FROM bad_words
				WHERE id = ?
			`, id)

			if err != nil {
				fmt.Println("❌ DELETE WORD ERROR:", err)
				return
			}

			fmt.Println("✅ WORD DELETED")

			sendWordsList(adminChatID)

			w.WriteHeader(200)
			return

		case strings.HasPrefix(payload, "toggle_mod:"):

			parts := strings.Split(payload, ":")
			targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)

			toggleMod(targetChatID)

			sendChatsList(adminChatID, userID)

			w.WriteHeader(200)
			return
		
		//кнопка управление
		case strings.HasPrefix(payload, "chat_manage:"):

			parts := strings.Split(payload, ":")
			targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)

			var chatTitle string

			err := db.QueryRow(`
				SELECT title
				FROM chats
				WHERE chat_id = ?
			`, targetChatID).Scan(&chatTitle)

			if err != nil {
				chatTitle = fmt.Sprintf("Чат %d", targetChatID)
			}

			kb := buildChatManageKeyboard(api, targetChatID)

			api.Messages.Send(
				context.Background(),
				maxbot.NewMessage().
					SetChat(chatID).
					SetFormat("html").
					SetText(fmt.Sprintf(
						"🛡 Управление чатом\n<b>%s</b>",
						chatTitle,
					)).
					AddKeyboard(kb),
			)

			w.WriteHeader(200)
			return
		
		
		case strings.HasPrefix(payload, "chat_users:"):

			parts := strings.Split(payload, ":")
			targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)

			fmt.Println("👥 CHAT USERS:", targetChatID)

			sendChatUsers(ctx, api, db, targetChatID, adminChatID)

			w.WriteHeader(200)
			return
		
		
		case strings.HasPrefix(payload, "unmute_user:"):

			parts := strings.Split(payload, ":")

			// защита
			if len(parts) < 3 {
				fmt.Println("UNMUTE PAYLOAD ERROR:", payload)
				w.WriteHeader(200)
				return
			}

			chatID, err := strconv.ParseInt(parts[1], 10, 64)
			if err != nil {
				fmt.Println("CHAT ID ERROR:", err)
				w.WriteHeader(200)
				return
			}

			userID, err := strconv.ParseInt(parts[2], 10, 64)
			if err != nil {
				fmt.Println("USER ID ERROR:", err)
				w.WriteHeader(200)
				return
			}

			fmt.Println("🔓 UNMUTE USER:", userID, "CHAT:", chatID)

			// =========================
			// 🗑 УДАЛЯЕМ МУТ
			// =========================

			_, err = db.Exec(`
				DELETE FROM chat_mutes
				WHERE chat_id = ? AND user_id = ?
			`, chatID, userID)

			if err != nil {
				fmt.Println("❌ UNMUTE ERROR:", err)

				api.Messages.Send(
					context.Background(),
					maxbot.NewMessage().
						SetChat(chatID).
						SetText("❌ Ошибка снятия мута"),
				)

				w.WriteHeader(200)
				return
			}

			// =========================
			// ✅ СООБЩЕНИЕ
			// =========================

			err = api.Messages.Send(
				context.Background(),
				maxbot.NewMessage().
					SetChat(adminChatID).
					SetText(fmt.Sprintf(
						"🔓 Пользователь <code>%d</code> размучен",
						userID,
					)).
					SetFormat("html"),
			)

			if err != nil {
				fmt.Println("SEND ERROR:", err)
			}

			// =========================
			// 🔄 ОБНОВЛЯЕМ СПИСОК
			// =========================

			sendChatUsers(
				context.Background(),
				api,
				db,
				chatID,
				adminChatID,
			)

			w.WriteHeader(200)
			return		

		case strings.HasPrefix(payload, "mute_user:"):

			parts := strings.Split(payload, ":")

			if len(parts) < 3 {
				fmt.Println("MUTE PAYLOAD ERROR:", payload)
				w.WriteHeader(200)
				return
			}

			chatID, err := strconv.ParseInt(parts[1], 10, 64)
			if err != nil {
				w.WriteHeader(200)
				return
			}

			userID, err := strconv.ParseInt(parts[2], 10, 64)
			if err != nil {
				w.WriteHeader(200)
				return
			}

			// мут на 1 час
			mutedUntil := time.Now().Add(1 * time.Hour).Unix()

			_, err = db.Exec(`
				INSERT OR REPLACE INTO chat_mutes (
					user_id,
					chat_id,
					muted_until
				)
				VALUES (?, ?, ?)
			`, userID, chatID, mutedUntil)

			if err != nil {

				fmt.Println("MUTE ERROR:", err)

				api.Messages.Send(
					context.Background(),
					maxbot.NewMessage().
						SetChat(adminChatID).
						SetText("❌ Ошибка мута"),
				)

				w.WriteHeader(200)
				return
			}

			// уведомление
			err = api.Messages.Send(
				context.Background(),
				maxbot.NewMessage().
					SetChat(adminChatID).
					SetFormat("html").
					SetText(fmt.Sprintf(
						"🔇 Пользователь <code>%d</code> замучен на 1 час",
						userID,
					)),
			)

			if err != nil {
				fmt.Println("SEND ERROR:", err)
			}

			// обновляем список
			sendChatUsers(
				context.Background(),
				api,
				db,
				chatID,
				adminChatID,
			)

			w.WriteHeader(200)
			return		
		
		

case strings.HasPrefix(payload, "allow_user:"):

	parts := strings.Split(payload, ":")

	if len(parts) < 4 {
		fmt.Println("ALLOW PAYLOAD ERROR:", payload)
		w.WriteHeader(200)
		return
	}

	targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)
	targetUserID, _ := strconv.ParseInt(parts[2], 10, 64)

	period := parts[3]

	var allowedUntil int64

	now := time.Now()

	switch period {

	case "7d":
		allowedUntil = now.Add(7 * 24 * time.Hour).Unix()

	case "15d":
		allowedUntil = now.Add(15 * 24 * time.Hour).Unix()

	case "30d":
		allowedUntil = now.Add(30 * 24 * time.Hour).Unix()

	case "forever":
		allowedUntil = 0

	default:
		fmt.Println("UNKNOWN PERIOD:", period)
		w.WriteHeader(200)
		return
	}

	_, err := db.Exec(`
		INSERT OR REPLACE INTO chat_permissions (
			chat_id,
			user_id,
			allowed_until,
			granted_by,
			created_at,
			updated_at
		)
		VALUES (?, ?, ?, ?, ?, ?)
	`,
		targetChatID,
		targetUserID,
		allowedUntil,
		userID,
		now.Unix(),
		now.Unix(),
	)

	if err != nil {

		fmt.Println("ALLOW SAVE ERROR:", err)

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(adminChatID).
				SetText("❌ Ошибка выдачи доступа"),
		)

		w.WriteHeader(200)
		return
	}

	activeText := "♾ Бессрочно"

	if allowedUntil > 0 {
		activeText = time.Unix(
			allowedUntil,
			0,
		).Format("02.01.2006 15:04")
	}

	err = api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(adminChatID).
			SetFormat("html").
			SetText(fmt.Sprintf(
				"✅ Пользователю <code>%d</code> выдан доступ\n\n⏳ До: %s",
				targetUserID,
				activeText,
			)),
	)

	if err != nil {
		fmt.Println("SEND ERROR:", err)
	}

	sendChatUsers(
		context.Background(),
		api,
		db,
		targetChatID,
		adminChatID,
	)

	w.WriteHeader(200)
	return

// ======================================================
// ✍️ ВРУЧНУЮ
// ======================================================

case strings.HasPrefix(payload, "allow_user_manual:"):

	parts := strings.Split(payload, ":")

	if len(parts) < 3 {
		w.WriteHeader(200)
		return
	}

	targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)
	targetUserID, _ := strconv.ParseInt(parts[2], 10, 64)

	setUserState(
		userID,
		fmt.Sprintf(
			"await_manual_days:%d:%d",
			targetChatID,
			targetUserID,
		),
	)

	var targetName string

	err := db.QueryRow(`
		SELECT first_name
		FROM chat_users
		WHERE chat_id = ? AND user_id = ?
	`,
		targetChatID,
		targetUserID,
	).Scan(&targetName)

	if err != nil || targetName == "" {
		targetName = fmt.Sprintf("%d", targetUserID)
	}

	api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(adminChatID).
			SetFormat("html").
			SetText(fmt.Sprintf(
				"✍️ Введите количество дней для <b>%s</b>",
				targetName,
			)),
	)

	w.WriteHeader(200)
	return

// ======================================================
// ❌ УБРАТЬ ДОСТУП
// ======================================================

case strings.HasPrefix(payload, "revoke_user:"):

	parts := strings.Split(payload, ":")

	if len(parts) < 3 {
		w.WriteHeader(200)
		return
	}

	targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)
	targetUserID, _ := strconv.ParseInt(parts[2], 10, 64)

	_, err := db.Exec(`
		DELETE FROM chat_permissions
		WHERE chat_id = ? AND user_id = ?
	`, targetChatID, targetUserID)

	if err != nil {

		fmt.Println("REVOKE ERROR:", err)

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(adminChatID).
				SetText("❌ Ошибка удаления доступа"),
		)

		w.WriteHeader(200)
		return
	}

	err = api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(adminChatID).
			SetFormat("html").
			SetText(fmt.Sprintf(
				"❌ Доступ пользователя <code>%d</code> удалён",
				targetUserID,
			)),
	)

	if err != nil {
		fmt.Println("SEND ERROR:", err)
	}

	sendChatUsers(
		context.Background(),
		api,
		db,
		targetChatID,
		adminChatID,
	)

	w.WriteHeader(200)
	return
























		
		
		
		
		
		
		
		
		}

		w.WriteHeader(200)
		return
	}

	// =========================
	// BOT STARTED
	// =========================
	if updateType == "bot_started" {

		userID := int64(upd["user_id"].(float64))
		chatID := int64(upd["chat_id"].(float64))

		sendWelcome(api, chatID, userID)

		w.WriteHeader(200)
		return
	}

	// =========================
	// MESSAGE
	// =========================
msg, ok := upd["message"].(map[string]interface{})
if !ok {
	w.WriteHeader(200)
	return
}

bodyMap, ok := msg["body"].(map[string]interface{})
if !ok {
	w.WriteHeader(200)
	return
}

text, _ := bodyMap["text"].(string)
mid, _ := bodyMap["mid"].(string)

sender, ok := msg["sender"].(map[string]interface{})
if !ok {
	w.WriteHeader(200)
	return
}

userIDFloat, ok := sender["user_id"].(float64)
if !ok {
	w.WriteHeader(200)
	return
}

userID := int64(userIDFloat)

// ✅ ДОБАВИТЬ
username, _ := sender["username"].(string)
firstName, _ := sender["first_name"].(string)

recipient := msg["recipient"].(map[string]interface{})

chatID := int64(recipient["chat_id"].(float64))
chatType, _ := recipient["chat_type"].(string)

// ✅ СОХРАНЕНИЕ USER
_, err := db.Exec(`
	INSERT OR REPLACE INTO chat_users (
		user_id,
		chat_id,
		username,
		first_name,
		last_seen
	)
	VALUES (?, ?, ?, ?, ?)
`,
	userID,
	chatID,
	username,
	firstName,
	time.Now().Unix(),
)

if err != nil {
	fmt.Println("❌ SAVE USER ERROR:", err)
}

	// =========================
	// STATE
	// =========================
	state := getUserState(userID)

	fmt.Println("STATE:", state)
	fmt.Println("TEXT:", text)

	// =========================
	// ДОБАВЛЕНИЕ МАТА
	// =========================
	if state == "await_word_add" {

		fmt.Println("ADDING WORD:", text)

		addBadWord(text)

		setUserState(userID, "")

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetText("✅ Слово добавлено"),
		)

		sendWordsList(chatID)

		w.WriteHeader(200)
		return
	}

	if strings.HasPrefix(state, "await_allow_user:") {

		parts := strings.Split(state, ":")

		targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)
		targetUserID, _ := strconv.ParseInt(text, 10, 64)

		until := time.Now().Add(30 * 24 * time.Hour).Unix()

		_, err := db.Exec(`
			INSERT OR REPLACE INTO allow_links (
				user_id,
				chat_id,
				until_date
			)
			VALUES (?, ?, ?)
		`, targetUserID, targetChatID, until)

		if err != nil {
			fmt.Println("❌ ALLOW SAVE ERROR:", err)
		}

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetText("✅ Пользователю разрешено размещение на 30 дней"),
		)

		setUserState(userID, "")

		w.WriteHeader(200)
		return
	}


//количество дней в ручную	
if strings.HasPrefix(state, "await_manual_days:") {

	parts := strings.Split(state, ":")

	if len(parts) < 3 {

		setUserState(userID, "")

		w.WriteHeader(200)
		return
	}

	targetChatID, _ := strconv.ParseInt(parts[1], 10, 64)
	targetUserID, _ := strconv.ParseInt(parts[2], 10, 64)

	days, err := strconv.Atoi(strings.TrimSpace(text))

	if err != nil || days <= 0 {

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetText("❌ Введите число дней"),
		)

		w.WriteHeader(200)
		return
	}

	allowedUntil := time.Now().
		Add(time.Duration(days) * 24 * time.Hour).
		Unix()

	_, err = db.Exec(`
		INSERT OR REPLACE INTO chat_permissions (
			chat_id,
			user_id,
			allowed_until,
			granted_by,
			created_at,
			updated_at
		)
		VALUES (?, ?, ?, ?, ?, ?)
	`,
		targetChatID,
		targetUserID,
		allowedUntil,
		userID,
		time.Now().Unix(),
		time.Now().Unix(),
	)

	if err != nil {

		fmt.Println("❌ MANUAL ALLOW ERROR:", err)

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetText("❌ Ошибка выдачи доступа"),
		)

		w.WriteHeader(200)
		return
	}

	setUserState(userID, "")

	api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(chatID).
			SetFormat("html").
			SetText(fmt.Sprintf(
				"✅ Доступ выдан на %d дней",
				days,
			)),
	)

	sendChatUsers(
		context.Background(),
		api,
		db,
		targetChatID,
		chatID,
	)

	w.WriteHeader(200)
	return
}

	// =========================
	// 🔇 MUTED CHECK (САМЫЙ ПЕРВЫЙ)
	// =========================
	if chatType != "dialog" {

		var mutedUntil int64

		err := db.QueryRow(`
			SELECT muted_until
			FROM chat_mutes
			WHERE user_id = ?
			AND chat_id = ?
		`, userID, chatID).Scan(&mutedUntil)

		if err == nil && mutedUntil > time.Now().Unix() && isModEnabled(chatID) {

			_, _ = api.Messages.DeleteMessage(
				context.Background(),
				mid,
			)

			w.WriteHeader(200)
			return
		}

		// авторазмут
		if err == nil && mutedUntil != 0 && mutedUntil <= time.Now().Unix() {

			_, _ = db.Exec(`
				DELETE FROM chat_mutes
				WHERE user_id = ?
				AND chat_id = ?
			`, userID, chatID)
		}
    }
	
	
	// =========================
	// /start
	// =========================
	if text == "/start" {

		if chatType != "dialog" {
			sendWelcome(api, chatID, userID)
		}

		addUser(userID)

		w.WriteHeader(200)
		return
	}

	// =========================
	// PRIVATE CHAT
	// =========================
	if chatType == "dialog" {
		addUser(userID)
		w.WriteHeader(200)
		return
	}

	// =========================
	// ФИЛЬТР ССЫЛКИ
	// =========================
if isModEnabled(chatID) &&
	containsLink(text, msg) &&
	!isChatAdmin(userID, chatID) &&
	!canSendLinks(userID, chatID) {

	_, _ = api.Messages.DeleteMessage(
		context.Background(),
		mid,
	)

	res, _ := api.Messages.SendWithResult(
		context.Background(),
		maxbot.NewMessage().
			SetChat(chatID).
			SetText("⛔ Ссылки запрещены"),
	)

	go func(mid string) {

		time.Sleep(10 * time.Second)

		api.Messages.DeleteMessage(
			context.Background(),
			mid,
		)

	}(res.Body.Mid)

	return
}

// =========================
// BAD WORDS + MUTE LOGIC (FIXED)
// =========================
if isModEnabled(chatID) && containsBadWords(text) {

	fmt.Println("🔥 BAD WORD TRIGGERED")

	// =========================
	// 1. СНАЧАЛА ПРОВЕРКА МУТА
	// =========================
	var mutedUntil int64

	err := db.QueryRow(`
		SELECT muted_until
		FROM chat_mutes
		WHERE user_id = ? AND chat_id = ?
	`, userID, chatID).Scan(&mutedUntil)

	if err != nil && err != sql.ErrNoRows {
		fmt.Println("❌ DB ERROR:", err)
		return
	}

	now := time.Now().Unix()

	if mutedUntil > now {
		_, delErr := api.Messages.DeleteMessage(
			context.Background(),
			mid,
		)

		if delErr != nil {
			fmt.Println("❌ DELETE MUTED MSG ERROR:", delErr)
		}

		fmt.Println("🔇 USER IS MUTED -> MESSAGE DELETED")
		w.WriteHeader(200)
		return
	}

	// =========================
	// 2. ВАРНЫ
	// =========================
	warns := addWarn(userID, chatID)

	fmt.Println("WARNS:", warns)

	// удалить сообщение
	_, _ = api.Messages.DeleteMessage(context.Background(), mid)

	// =========================
	// 3. ЕСЛИ 3 ВАРНА -> МУТ
	// =========================
	if warns >= 3 {

		fmt.Println("🔇 MUTE TRIGGERED")

		muteUntil := time.Now().Add(1 * time.Hour).Unix()

		_, err := db.Exec(`
			INSERT OR REPLACE INTO chat_mutes (
				user_id,
				chat_id,
				muted_until
			)
			VALUES (?, ?, ?)
		`, userID, chatID, muteUntil)

		if err != nil {
			fmt.Println("❌ MUTE SAVE ERROR:", err)
		}

		// СБРОС ВАРНОВ ПО ЧАТУ
		_, err = db.Exec(`
			UPDATE chat_warns
			SET warns = 0
			WHERE user_id = ? AND chat_id = ?
		`, userID, chatID)

		if err != nil {
			fmt.Println("❌ RESET WARNS ERROR:", err)
		}

		// сообщение о муте
res, err := api.Messages.SendWithResult(
	context.Background(),
	maxbot.NewMessage().
		SetChat(chatID).
		SetText("🔇 Пользователь замьючен на 1 час за нарушения"),
)

if err != nil {
	fmt.Println("❌ MUTE MSG ERROR:", err)
	return
}

// автоудаление сообщения о муте
go func(mid string) {

	time.Sleep(10 * time.Second)

	_, err := api.Messages.DeleteMessage(
		context.Background(),
		mid,
	)

	if err != nil {
		fmt.Println("❌ DELETE MUTE MSG ERROR:", err)
	} else {
		fmt.Println("🗑 MUTE MESSAGE DELETED")
	}

}(res.Body.Mid)

		return
	}

	// =========================
	// 4. WARN MESSAGE (1-2)
	// =========================
	fmt.Println("⚠️ WARN MESSAGE")

	res, err := api.Messages.SendWithResult(
		context.Background(),
		maxbot.NewMessage().
			SetChat(chatID).
			SetText(fmt.Sprintf("🤬 Мат запрещён\n⚠️ Варн: %d/3", warns)),
	)

	if err != nil {
		fmt.Println("❌ WARN SEND ERROR:", err)
		return
	}

	go func(mid string) {
		time.Sleep(10 * time.Second)
		api.Messages.DeleteMessage(context.Background(), mid)
	}(res.Body.Mid)

	return
}	



	// =========================
	// SAVE CHAT
	// =========================
	chatInfo, err := api.Chats.GetChat(context.Background(), chatID)
	if err != nil {
		return
	}

	title := chatInfo.Title
	if title == "" {
		title = "Без названия"
	}

saveChat(
	chatID,
	title,
	chatInfo.Link,
	chatInfo.ParticipantsCount,
	userID,
)

// 🔥 проверяем админ ли бот
updateChatAdminStatus(chatID)

addUser(userID)

w.WriteHeader(200)
}

func sendChatUsers(
	ctx context.Context,
	api *maxbot.Api,
	db *sql.DB,
	chatID int64,
	adminChatID int64,
) {

	fmt.Println("👥 CHAT USERS:", chatID)

	// =========================
	// 🏷 CHAT TITLE
	// =========================

	var chatTitle string
	err := db.QueryRow(`
		SELECT title
		FROM chats
		WHERE chat_id = ?
	`, chatID).Scan(&chatTitle)

	if err != nil {
		chatTitle = fmt.Sprintf("Чат %d", chatID)
	}

	// =========================
	// 👥 USERS
	// =========================

	rows, err := db.Query(`
		SELECT user_id, username, first_name, last_seen
		FROM chat_users
		WHERE chat_id = ?
		ORDER BY last_seen DESC
		LIMIT 50
	`, chatID)

	if err != nil {
		fmt.Println("DB ERROR:", err)
		return
	}
	defer rows.Close()

	count := 0

for rows.Next() {

	var uid int64
	var username string
	var firstName string
	var lastSeen int64

	err := rows.Scan(&uid, &username, &firstName, &lastSeen)
	if err != nil {
		fmt.Println("SCAN ERROR:", err)
		continue
	}

	// =========================
	// 🛡 МУТ
	// =========================

	var mutedUntil int64

	err = db.QueryRow(`
		SELECT muted_until
		FROM chat_mutes
		WHERE chat_id = ? AND user_id = ?
	`, chatID, uid).Scan(&mutedUntil)

	isMuted := false
	if err == nil && mutedUntil > time.Now().Unix() {
		isMuted = true
	}

	userStatus := "🟢 Активен"
	if isMuted {
		userStatus = "🔴 В муте"
	}

	// =========================
	// 💎 ПОДПИСКА / ДОСТУП
	// =========================

var activeUntil int64

err = db.QueryRow(`
	SELECT allowed_until
	FROM chat_permissions
	WHERE chat_id = ? AND user_id = ?
`, chatID, uid).Scan(&activeUntil)

now := time.Now().Unix()

activeText := "❌ доступа нет"

// нет записи
if err != nil {
	activeText = "❌ доступа нет"
} else {

	// бессрочный доступ
	if activeUntil == 0 {
		activeText = "♾ бессрочно"
	} else if activeUntil > now {
		activeText = time.Unix(activeUntil, 0).Format("02.01 15:04")
	} else {
		activeText = "⛔ истёк"
	}
}

	
		count++

		// =========================
		// 👤 NAME
		// =========================

		name := firstName
		if name == "" {
			name = "Без имени"
		}

		if username != "" {
			name += " @" + username
		}



		// =========================
		// 🧾 CARD TEXT
		// =========================

		cardText := fmt.Sprintf(
			"🆔 <b>%s</b> <code>%d</code>\n"+
			"<b>💬 Чат:</b> %s\n"+
			"🕒 %s\n"+
			"<b>🛡 Модерация:</b> %s\n"+
			"<b>💰 Доступ до:</b> %s",
			name,
			uid,
			chatTitle,
			time.Unix(lastSeen, 0).Format("02.01 15:04"),
			userStatus,
			activeText,
		)

		// =========================
		// 🎛 KEYBOARD
		// =========================

		kb := api.Messages.NewKeyboardBuilder()

		kb.AddRow().
			AddCallback(
				"7 дней",
				schemes.POSITIVE,
				fmt.Sprintf("allow_user:%d:%d:7d", chatID, uid),
			).
			AddCallback(
				"15 дней",
				schemes.POSITIVE,
				fmt.Sprintf("allow_user:%d:%d:15d", chatID, uid),
			).
			AddCallback(
				"30 дней",
				schemes.POSITIVE,
				fmt.Sprintf("allow_user:%d:%d:30d", chatID, uid),
			)

		kb.AddRow().
			AddCallback(
				"♾ бессрочно",
				schemes.POSITIVE,
				fmt.Sprintf("allow_user:%d:%d:forever", chatID, uid),
			).
			AddCallback(
				"✍️ вручную",
				schemes.POSITIVE,
				fmt.Sprintf("allow_user_manual:%d:%d", chatID, uid),
				).
			AddCallback(
				"❌ убрать",
				schemes.NEGATIVE,
				fmt.Sprintf("revoke_user:%d:%d", chatID, uid),
			)


		// 🔥 динамическая кнопка
if isMuted {

	kb.AddRow().AddCallback(
		"🔓 Размутить",
		schemes.POSITIVE,
		fmt.Sprintf("unmute_user:%d:%d", chatID, uid),
	)

} else {

	kb.AddRow().AddCallback(
		"🔇 Мут на 1 час",
		schemes.NEGATIVE,
		fmt.Sprintf("mute_user:%d:%d:1h", chatID, uid),
	)
}




		// =========================
		// 📤 SEND CARD
		// =========================

		err = api.Messages.Send(
			ctx,
			maxbot.NewMessage().
				SetChat(adminChatID).
				SetFormat("html").
				SetText(cardText).
				AddKeyboard(kb),
		)

		if err != nil {
			fmt.Println("SEND ERROR:", err)
		}
	}

	// =========================
	// EMPTY STATE
	// =========================

	if count == 0 {

		err = api.Messages.Send(
			ctx,
			maxbot.NewMessage().
				SetChat(adminChatID).
				SetText("👥 Участники чата: пусто"),
		)

		if err != nil {
			fmt.Println("SEND ERROR:", err)
		}
	}

	// =========================
	// CHAT MANAGE MENU
	// =========================

	kb := buildChatManageKeyboard(api, chatID)

	err = api.Messages.Send(
		ctx,
		maxbot.NewMessage().
			SetChat(adminChatID).
			SetFormat("html").
			SetText(fmt.Sprintf(
				"🛡 Управление чатом\n<b>%s</b>",
				chatTitle,
			)).
			AddKeyboard(kb),
	)

	if err != nil {
		fmt.Println("SEND ERROR:", err)
	}
}


func isChatAdmin(userID int64, chatID int64) bool {

	var ownerID int64

	err := db.QueryRow(`
		SELECT owner_id
		FROM chats
		WHERE chat_id = ?
	`,
		chatID,
	).Scan(&ownerID)

	if err != nil {
		return false
	}

	return ownerID == userID
}

func cleanupExpiredPermissions() {

	now := time.Now().Unix()

	_, err := db.Exec(`
		DELETE FROM chat_permissions
		WHERE allowed_until > 0
		AND allowed_until < ?
	`, now)

	if err != nil {
		fmt.Println("CLEANUP ERROR:", err)
	}
}

func buildChatManageKeyboard(
	api *maxbot.Api,
	targetChatID int64,
) *maxbot.Keyboard {

	kb := api.Messages.NewKeyboardBuilder()

	kb.AddRow().
		AddCallback(
			"✅ Разрешить размещение",
			schemes.POSITIVE,
			fmt.Sprintf("allow_links:%d", targetChatID),
		)

	kb.AddRow().
		AddCallback(
			"👥 Участники",
			schemes.POSITIVE,
			fmt.Sprintf("chat_users:%d", targetChatID),
		)

	/*
	kb.AddRow().
		AddCallback(
			"📜 Мат слова",
			schemes.SECONDARY,
			fmt.Sprintf("chat_words:%d", targetChatID),
		)
	*/

	kb.AddRow().
		AddCallback(
			"🔙 Назад",
			schemes.NEGATIVE,
			"my_chats",
		)

	return kb
}






func sendUserChats(chatID int64, userID int64) {

rows, err := db.Query(`
	SELECT
		chat_id,
		title,
		link,
		participants_count,
		is_admin,
		mod_enabled
	FROM chats
	WHERE owner_id = ?
`, userID)

	if err != nil {
		fmt.Println("❌ QUERY ERROR:", err)
		return
	}

	defer rows.Close()

	found := false
	
kbTop := api.Messages.NewKeyboardBuilder()

kbTop.AddRow().
	AddCallback(
		"🟢 Включить всё",
		schemes.POSITIVE,
		"enable_all_my_mods",
	).
	AddCallback(
		"🔴 Выключить всё",
		schemes.NEGATIVE,
		"disable_all_my_mods",
	)

api.Messages.Send(
	context.Background(),
	maxbot.NewMessage().
		SetChat(chatID).
		SetText("⚙️ Массовое управление модерацией").
		AddKeyboard(kbTop),
)

time.Sleep(1 * time.Second)

	for rows.Next() {

		var targetChatID int64
		var title string
		var link string
		var participants int
		var isAdmin int
		var modEnabled int

		err := rows.Scan(
			&targetChatID,
			&title,
			&link,
			&participants,
			&isAdmin,
			&modEnabled,
		)

		if err != nil {
			fmt.Println("SCAN ERROR:", err)
			continue
		}



		found = true

		adminStatus := "❌"
		if isAdmin == 1 {
			adminStatus = "✅"
		}

		modStatus := "🔴 OFF"
		if modEnabled == 1 {
			modStatus = "🟢 ON"
		}

		text := fmt.Sprintf(
			"%s %s\n👥 %d участников\n%s\n\nМодерация: %s",
			adminStatus,
			title,
			participants,
			link,
			modStatus,
		)

		kb := api.Messages.NewKeyboardBuilder()

		kb.AddRow().
			AddCallback(
				"🛡 Управление",
				schemes.POSITIVE,
				fmt.Sprintf("chat_manage:%d", targetChatID),
			)

		btnText := "🟢 Включить"
		if modEnabled == 1 {
			btnText = "🔴 Выключить"
		}

		kb.AddRow().
			AddCallback(
				btnText,
				schemes.POSITIVE,
				fmt.Sprintf("toggle_mod:%d", targetChatID),
			)

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetText(text).
				AddKeyboard(kb),
		)
	}

	if found {

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetText("📋 Меню").
				AddKeyboard(buildMainMenu(api, userID)),
		)
		
	}




	if !found {

		api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetFormat("html").
				SetText("💬 У вас пока нет чатов"),
		)
	}
}

func isPrivate(chatType string) bool {
	return chatType == "dialog"
}

func sendWordsList(chatID int64) {

rows, err := db.Query(`
	SELECT id, word
	FROM bad_words
`)

	if err != nil {
		fmt.Println("❌ QUERY ERROR:", err)
		return
	}

	defer rows.Close()

		text := "📛 Список запрещённых слов\n\n"

		kb := api.Messages.NewKeyboardBuilder()

		for rows.Next() {

			var id int64
			var word string

			err = rows.Scan(&id, &word)
			if err != nil {
				continue
			}

			text += fmt.Sprintf("• %s\n", word)

			kb.AddRow().
				AddCallback(
					fmt.Sprintf("❌ %s", word),
					schemes.NEGATIVE,
					fmt.Sprintf("delete_word:%d", id),
				)
		}

	// кнопка назад


	kb.AddRow().
		AddCallback("➕ Добавить мат", schemes.POSITIVE, "admin_add_word")

	kb.AddRow().AddCallback("🏠 Назад в админку", schemes.POSITIVE, "admin_panel")

	api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(chatID).
			SetText(text).
			AddKeyboard(kb),
	)
}

//	kb.AddRow().
//		AddCallback("♻️ Сбросить варны", schemes.NEGATIVE, "admin_reset_warns")
	
func setUserState(userID int64, state string) {
	userStates[userID] = state
}

func getUserState(userID int64) string {
	return userStates[userID]
}

func addBadWord(word string) {

	_, err := db.Exec(`
		INSERT INTO bad_words(word)
		VALUES(?)
	`, strings.ToLower(word))

	if err != nil {
		fmt.Println("❌ ADD WORD ERROR:", err)
		return
	}

	fmt.Println("✅ BAD WORD ADDED:", word)
}

//============================================

func updateChatAdminStatus(chatID int64) {

	fmt.Println("🔍 CHECK ADMIN:", chatID)

	chatInfo, err := api.Chats.GetChat(
		context.Background(),
		chatID,
	)

	if err != nil {

		fmt.Println("❌ CHAT INFO ERROR:", err)

		removeChat(chatID)

		return
	}

	fmt.Printf("CHAT INFO: %+v\n", chatInfo)

	isAdmin := 0

	// если бот может читать чат —
	// считаем что он ещё в чате
	if chatInfo.Title != "" {
		isAdmin = 1
	}

	_, err = db.Exec(`
		UPDATE chats
		SET is_admin = ?
		WHERE chat_id = ?
	`, isAdmin, chatID)

	if err != nil {
		fmt.Println("❌ UPDATE ADMIN ERROR:", err)
		return
	}

	// если чат недоступен
	if isAdmin == 0 {

		fmt.Println("🗑 REMOVE DEAD CHAT:", chatID)

		removeChat(chatID)

		return
	}

	fmt.Println("✅ CHAT ACTIVE:", chatID)
}


//2
func containsBadWords(text string) bool {

	clean := normalize(text)

	rows, err := db.Query(`SELECT word FROM bad_words`)
	if err != nil {
		fmt.Println("DB error:", err)
		return false
	}
	defer rows.Close()

	for rows.Next() {
		var w string
		rows.Scan(&w)

		w = normalize(w)

		if strings.Contains(clean, w) {
			return true
		}
	}

	return false
}












//3
func main() {

	fmt.Println("🚀 WEBHOOK BOT START")

	initDB()
	seedBadWords()
	// очистка просроченных доступов
	go func() {

		for {

			cleanupExpiredPermissions()

			time.Sleep(1 * time.Hour)
		}
	}()

	
	//seedBadWords()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("BOT OK"))
	})

	http.HandleFunc("/webhook", webhookHandler)

	fmt.Println("🚀 SERVER START :8080")

	log.Fatal(http.ListenAndServe(":8080", nil))
}






//5
func normalize(text string) string {
	text = strings.ToLower(text)

	// всё кроме букв и цифр → пробел
	re := regexp.MustCompile(`[^a-zа-я0-9]+`)
	text = re.ReplaceAllString(text, " ")

	// склеиваем обратно
	return strings.Join(strings.Fields(text), "")
}




func sendChatsList(chatID int64, userID int64) {

	fmt.Println("🚀 SEND CHAT LIST START")
	fmt.Println("👉 ADMIN CHAT:", chatID)
	fmt.Println("👉 REQUEST BY USER:", userID)

	rows, err := db.Query(`
		SELECT chat_id, title, link,
		       participants_count,
		       is_admin,
		       mod_enabled,
		       owner_id
		FROM chats
	`)

	if err != nil {
		fmt.Println("❌ QUERY ERROR:", err)
		return
	}

	defer rows.Close()

	count := 0

	for rows.Next() {

		var targetChatID int64
		var title string
		var link string
		var participants int
		var isAdmin int
		var modEnabled int
		var ownerID int64
		var ownerName string

		err = rows.Scan(
			&targetChatID,
			&title,
			&link,
			&participants,
			&isAdmin,
			&modEnabled,
			&ownerID,
		)

		if err != nil {
			fmt.Println("❌ SCAN ERROR:", err)
			continue
		}

		fmt.Println("📦 CHAT:", targetChatID, title)

		// ================= OWNER NAME =================

		err = db.QueryRow(`
			SELECT first_name
			FROM chat_users
			WHERE user_id = ?
			LIMIT 1
		`, ownerID).Scan(&ownerName)

		if err != nil || ownerName == "" {
			ownerName = fmt.Sprintf("%d", ownerID)
		}

		// ================= STATUS =================

		adminStatus := "❌"
		if isAdmin == 1 {
			adminStatus = "✅"
		}

		modStatus := "🔴 OFF"
		if modEnabled == 1 {
			modStatus = "🟢 ON"
		}

		// ================= TEXT =================

		text := fmt.Sprintf(
			"%s <b>%s</b>\n"+
				"👥 %d участников\n"+
				"👑 <b>Администратор:</b> %s\n"+
				"🔗 %s\n\n"+
				"🛡 Модерация: %s",
			adminStatus,
			title,
			participants,
			ownerName,
			link,
			modStatus,
		)

		fmt.Println("📤 SENDING CHAT CARD:", targetChatID)

		// ================= KEYBOARD =================

		kb := api.Messages.NewKeyboardBuilder()

		btnText := "🟢 Включить"
		if modEnabled == 1 {
			btnText = "🔴 Выключить"
		}

		kb.AddRow().AddCallback(
			btnText,
			schemes.POSITIVE,
			fmt.Sprintf("toggle_mod:%d", targetChatID),
		)

		// ================= SEND =================

		err = api.Messages.Send(
			context.Background(),
			maxbot.NewMessage().
				SetChat(chatID).
				SetFormat("html").
				SetText(text).
				AddKeyboard(kb),
		)

		if err != nil {
			fmt.Println("❌ SEND ERROR:", err)
		}

		count++
	}

	fmt.Println("📊 TOTAL CHATS SENT:", count)

	// ================= END =================

	endKb := api.Messages.NewKeyboardBuilder()

	endKb.AddRow().
		AddCallback("🏠 Главное меню", schemes.POSITIVE, "admin_panel")

	err = api.Messages.Send(
		context.Background(),
		maxbot.NewMessage().
			SetChat(chatID).
			SetText("📋 Конец списка").
			AddKeyboard(endKb),
	)

	if err != nil {
		fmt.Println("❌ END MESSAGE ERROR:", err)
	}
}


func removeChat(chatID int64) {

	fmt.Println("🗑 REMOVE CHAT:", chatID)

	_, err := db.Exec(`
		DELETE FROM chats
		WHERE chat_id = ?
	`, chatID)

	if err != nil {
		fmt.Println("❌ DELETE CHAT ERROR:", err)
	}

	// users
	_, _ = db.Exec(`
		DELETE FROM chat_users
		WHERE chat_id = ?
	`, chatID)

	// permissions
	_, _ = db.Exec(`
		DELETE FROM chat_permissions
		WHERE chat_id = ?
	`, chatID)

	// mutes
	_, _ = db.Exec(`
		DELETE FROM chat_mutes
		WHERE chat_id = ?
	`, chatID)

	fmt.Println("✅ CHAT REMOVED:", chatID)
}

//==================================
// БАЗА ДАННЫХ
//==================================
//6
func initDB() {

	var err error

	db, err = sql.Open("sqlite3", "maxcontrol.db")
	if err != nil {
		log.Fatal(err)
	}
	
	// =====================
	// пользователи
	// =====================
	usersQuery := `
	CREATE TABLE IF NOT EXISTS users (
		user_id INTEGER PRIMARY KEY,
		role TEXT DEFAULT 'user'
	)
	`

	_, err = db.Exec(usersQuery)
	if err != nil {
		panic(err)
	}

	// =====================
	// мат слова
	// =====================
	badWordsQuery := `
	CREATE TABLE IF NOT EXISTS bad_words (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		word TEXT UNIQUE
	)
	`

	_, err = db.Exec(badWordsQuery)
	if err != nil {
		panic(err)
	}
	
	// =====================
	// чаты
	// =====================
	chatsQuery := `
	CREATE TABLE IF NOT EXISTS chats (
		chat_id INTEGER PRIMARY KEY,
		title TEXT,
		link TEXT,
		participants_count INTEGER DEFAULT 0,
		mod_enabled INTEGER DEFAULT 0,
		is_admin INTEGER DEFAULT 0,
		owner_id INTEGER DEFAULT 0
	)
	`

	_, err = db.Exec(chatsQuery)
	if err != nil {
		panic(err)
	}
	
	// =====================
	// chat mutes
	// =====================
	chatMutesQuery := `
	CREATE TABLE IF NOT EXISTS chat_mutes (
		user_id INTEGER,
		chat_id INTEGER,
		muted_until INTEGER DEFAULT 0,
		PRIMARY KEY(user_id, chat_id)
	)
	`

	_, err = db.Exec(chatMutesQuery)
	if err != nil {
		panic(err)
	}


	chatWarnsQuery := `	
	CREATE TABLE IF NOT EXISTS chat_warns (
		user_id INTEGER NOT NULL,
		chat_id INTEGER NOT NULL,
		warns INTEGER DEFAULT 0,
		PRIMARY KEY(user_id, chat_id)
	)
	`

	_, err = db.Exec(chatWarnsQuery)
	if err != nil {
		panic(err)
	}
	

	allow_links_query := `
	CREATE TABLE IF NOT EXISTS allow_links (
		user_id INTEGER,
		chat_id INTEGER,
		until_date INTEGER DEFAULT 0,
		PRIMARY KEY(user_id, chat_id)
	)
	`

	_, err = db.Exec(allow_links_query)
	if err != nil {
		panic(err)
	}
	

    chat_users_query := `
	CREATE TABLE IF NOT EXISTS chat_users (
		user_id INTEGER,
		chat_id INTEGER,

		username TEXT,
		first_name TEXT,

		last_seen INTEGER,

		PRIMARY KEY(user_id, chat_id)
	)
    `

	_, err = db.Exec(chat_users_query)
	if err != nil {
		panic(err)
	}
	
	
	chat_permissions_query := `
	CREATE TABLE IF NOT EXISTS chat_permissions (

		id INTEGER PRIMARY KEY AUTOINCREMENT,

		chat_id INTEGER NOT NULL,
		user_id INTEGER NOT NULL,

		allowed_until INTEGER DEFAULT 0,

		granted_by INTEGER DEFAULT 0,

		created_at INTEGER DEFAULT 0,
		updated_at INTEGER DEFAULT 0,

		reason TEXT DEFAULT '',

		UNIQUE(chat_id, user_id)

	)
	`

	_, err = db.Exec(chat_permissions_query)
	if err != nil {
		panic(err)
	}



	// =====================
	// индекс users
	// =====================
	_, err = db.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS idx_users_user_id ON users(user_id)
	`)
	if err != nil {
		panic(err)
	}
	
	_, err = db.Exec(`
	CREATE INDEX IF NOT EXISTS idx_chat_permissions_chat_user
	ON chat_permissions(chat_id, user_id)
	`)
	if err != nil {
		panic(err)
	}


	fmt.Println("✅ База данных готова")
}

//сохраняем чаты
func saveChat(chatID int64, title, link string, participants int, ownerID int64) {

	if title == "" {
		title = "Без названия"
	}

	_, err := db.Exec(`
	INSERT INTO chats (
		chat_id,
		title,
		link,
		participants_count,
		owner_id
	)
	VALUES (?, ?, ?, ?, ?)

	ON CONFLICT(chat_id)
	DO UPDATE SET
		title = excluded.title,
		link = excluded.link,
		participants_count = excluded.participants_count
	`,
		chatID,
		title,
		link,
		participants,
		ownerID,
	)

	if err != nil {
		fmt.Println("❌ SAVE CHAT ERROR:", err)
	}
}

func canSendLinks(userID int64, chatID int64) bool {

	var allowedUntil int64

	err := db.QueryRow(`
		SELECT allowed_until
		FROM chat_permissions
		WHERE chat_id = ? AND user_id = ?
	`,
		chatID,
		userID,
	).Scan(&allowedUntil)

	// записи нет
	if err != nil {
		return false
	}

	// бессрочный доступ
	if allowedUntil == 0 {
		return true
	}

	// время ещё активно
	if allowedUntil > time.Now().Unix() {
		return true
	}

	return false
}


//сохранеие пользователя
//7
func addUser(userID int64) {

	_, err := db.Exec(`
		INSERT OR IGNORE INTO users (user_id)
		VALUES (?)
	`, userID)

	if err != nil {
		fmt.Println("Ошибка addUser:", err)
	}
}



//8
func addWarn(userID int64, chatID int64) int {

	var warns int

	err := db.QueryRow(`
		SELECT warns
		FROM chat_warns
		WHERE user_id = ? AND chat_id = ?
	`, userID, chatID).Scan(&warns)

	if err != nil {
		warns = 0
	}

	warns++

	_, err = db.Exec(`
		INSERT OR REPLACE INTO chat_warns (user_id, chat_id, warns)
		VALUES (?, ?, ?)
	`, userID, chatID, warns)

	if err != nil {
		fmt.Println("❌ WARN SAVE ERROR:", err)
	}

	return warns
}


//Проверка админ ли бот
func updateBotAdminStatus(chatID int64) {

	isAdmin := 0

	// пробуем удалить несуществующее сообщение
	_, err := api.Messages.DeleteMessage(
		context.Background(),
		"test",
	)

	// если ошибка НЕ permission denied
	// значит права есть
	if err == nil {
		isAdmin = 1
	}

	_, err = db.Exec(`
	UPDATE chats
	SET is_admin = ?
	WHERE chat_id = ?
	`, isAdmin, chatID)

	if err != nil {
		fmt.Println("❌ UPDATE CHAT ERROR:", err)
	}
}




//9
func containsLink(text string, msg map[string]interface{}) bool {

	// приводим к нижнему регистру
	text = strings.ToLower(text)

	// =========================
	// 1. обычные ссылки
	// =========================
	urlRegex := regexp.MustCompile(`(?i)(https?:\/\/|www\.)\S+`)

	if urlRegex.MatchString(text) {
		return true
	}

	// =========================
	// 2. домены без http
	// google.com
	// discord.gg
	// t.me/test
	// =========================
	domainRegex := regexp.MustCompile(`(?i)\b([a-z0-9-]+\.)+(ru|com|net|org|gg|me|io|tv|xyz)\b`)

	if domainRegex.MatchString(text) {
		return true
	}

	// =========================
	// 3. ссылки через пробел
	// google com
	// discord gg
	// =========================
	spacedRegex := regexp.MustCompile(`(?i)\b[a-z0-9-]+\s+(ru|com|net|org|gg|me|io|tv|xyz)\b`)

	if spacedRegex.MatchString(text) {
		return true
	}

	// =========================
	// attachments
	// =========================
	body, ok := msg["body"].(map[string]interface{})
	if !ok {
		return false
	}

	atts, ok := body["attachments"].([]interface{})
	if !ok {
		return false
	}

	for _, a := range atts {

		att, ok := a.(map[string]interface{})
		if !ok {
			continue
		}

		// тип attachment
		attType, _ := att["type"].(string)

		// разрешаем фото и видео
		if attType == "image" || attType == "video" {
			continue
		}

		payload, ok := att["payload"].(map[string]interface{})
		if !ok {
			continue
		}

		url, ok := payload["url"].(string)

		if ok && strings.Contains(strings.ToLower(url), "http") {
			return true
		}
	}

	return false
}


//=============================================
// админ панель
//=============================================
func sendAdminPanel(chatID int64) {

	kb := api.Messages.NewKeyboardBuilder()
	


	kb.AddRow().
		AddCallback("📊 Статистика", schemes.POSITIVE, "admin_stats")
		
	kb.AddRow().
		AddCallback("📋 Чаты", schemes.POSITIVE, "admin_chats")

	kb.AddRow().
		AddCallback("📝 Список матов", schemes.POSITIVE, "admin_words")



	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetFormat("html").
		SetText("🛠 Админ панель").
		AddKeyboard(kb)

	err := api.Messages.Send(context.Background(), msg)
	if err != nil {
		fmt.Println("❌ ADMIN PANEL ERROR:", err)
	}
}










//=============стартовая страница
// ================= ПРИВЕТСТВИЕ =================

func sendWelcome(api *maxbot.Api, chatID int64, userID int64) {

	photo, err := api.Uploads.UploadPhotoFromFile(
		context.Background(),
		"1.png",
	)

	if err != nil {
		log.Println("❌ UploadPhotoFromFile:", err)
		return
	}

	kb := buildMainMenu(api, userID)

	msg := maxbot.NewMessage().
		SetChat(chatID).
		SetFormat("html").
		SetText(
			"🚀 <b>MAX Control Bot</b>\n\n" +
				"🛡 Защита чатов от:\n" +
				"• ссылок\n" +
				"• мата\n" +
				"• спама\n\n" +
				"⚡ Добро пожаловать!",
		).
		AddKeyboard(kb).
		AddPhoto(photo)

	err = api.Messages.Send(context.Background(), msg)

	if err != nil {
		fmt.Println("❌ SEND ERROR:", err)
	}
}

func buildMainMenu(api *maxbot.Api, userID int64) *maxbot.Keyboard {

	kb := api.Messages.NewKeyboardBuilder()

	kb.AddRow().
		AddCallback("🚀 Начать", schemes.POSITIVE, "start")

	kb.AddRow().
		AddCallback("💬 Мои чаты", schemes.POSITIVE, "my_chats")

	kb.AddRow().
		AddCallback("➕ Добавить чат", schemes.POSITIVE, "add_chat")

	if isAdmin(userID) {
		kb.AddRow().
			AddCallback("👑 Админка", schemes.POSITIVE, "admin_panel")
	}

	return kb
}


func isModEnabled(chatID int64) bool {
	var v int

	err := db.QueryRow(`
		SELECT mod_enabled
		FROM chats
		WHERE chat_id = ?
	`, chatID).Scan(&v)

	if err != nil {
		return true // по умолчанию выключено
	}

	return v == 1
}


func toggleMod(chatID int64) {

	var enabled int

	db.QueryRow(`
		SELECT mod_enabled
		FROM chats
		WHERE chat_id = ?
	`, chatID).Scan(&enabled)

	newValue := 1
	if enabled == 1 {
		newValue = 0
	}

	_, err := db.Exec(`
		UPDATE chats
		SET mod_enabled = ?
		WHERE chat_id = ?
	`, newValue, chatID)

	if err != nil {
		fmt.Println("❌ TOGGLE MOD ERROR:", err)
		return
	}

	// 🧹 очищаем муты при выключении
	if newValue == 0 {

		_, err := db.Exec(`
			DELETE FROM chat_mutes
			WHERE chat_id = ?
		`, chatID)

		if err != nil {
			fmt.Println("❌ CLEAR MUTES ERROR:", err)
		} else {
			fmt.Println("🧹 CHAT MUTES CLEARED")
		}
	}
}











func seedBadWords() {
	words := []string{
		"хуй",
		"пизд",
		"бляд",
		"еба",
		"ебл",
		"сука",
		"дроч",
		"залуп",
		"мудак",
		"шлюха",
		"хрен",
		"хрин",
		"хер",
		"сиськи",
		"секс",
		"минет",
		"сперм",
		"пися",
		"порно",
		"трах",
	}

	for _, w := range words {
		_, err := db.Exec(`
			INSERT OR IGNORE INTO bad_words (word)
			VALUES (?)
		`, w)

		if err != nil {
			fmt.Println("❌ SEED ERROR:", w, err)
		}
	}

	fmt.Println("✅ bad_words заполнены")
}