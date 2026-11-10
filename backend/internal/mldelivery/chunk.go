package mldelivery

import (
	"regexp"
	"strings"
)

// ChunkChars — предел размера части источника для одного запроса к модели.
// Тред в 42 тыс. символов (260 ответов) укладывается в две части, тред в 1000+ ответов — в
// несколько; граница всегда проходит между сообщениями.
const ChunkChars = 30000

// msgStartRe — начало сообщения в тексте треда: «[<id из 17 символов>] » (см. rcThread.Text).
var msgStartRe = regexp.MustCompile(`^\[[A-Za-z0-9]{17}\] `)

// Message — сообщение треда: id и полный текст (с переносами внутри сообщения).
type Message struct {
	ID   string
	Text string
}

// ParseThread разбирает текст треда на сообщения. Строки без префикса [id] относятся
// к предыдущему сообщению. Строки до первого префикса отбрасываются.
func ParseThread(text string) []Message {
	var out []Message
	for _, line := range strings.Split(text, "\n") {
		if msgStartRe.MatchString(line) {
			out = append(out, Message{ID: line[1:18], Text: line})
			continue
		}
		if len(out) > 0 {
			out[len(out)-1].Text += "\n" + line
		}
	}
	return out
}

// SplitThread режет текст треда на части не длиннее limit символов по границам сообщений.
// Одно сообщение длиннее limit остаётся целой частью (не режется).
func SplitThread(text string, limit int) []string {
	return pack(messageTexts(ParseThread(text)), limit)
}

// SplitText режет обычный текст (PRD) на части не длиннее limit символов по границам строк.
func SplitText(text string, limit int) []string {
	return pack(strings.Split(strings.TrimRight(text, "\n"), "\n"), limit)
}

func messageTexts(ms []Message) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Text
	}
	return out
}

func pack(units []string, limit int) []string {
	var chunks []string
	var b strings.Builder
	n := 0
	flush := func() {
		if b.Len() > 0 {
			chunks = append(chunks, b.String())
			b.Reset()
			n = 0
		}
	}
	for _, u := range units {
		l := len([]rune(u)) + 1
		if n > 0 && n+l > limit {
			flush()
		}
		b.WriteString(u)
		b.WriteString("\n")
		n += l
	}
	flush()
	return chunks
}
