package mailbox

import (
	"strings"
	"testing"
)

func TestParseBody(t *testing.T) {
	raw := strings.ReplaceAll(`MIME-Version: 1.0
Content-Type: multipart/mixed; boundary=a

--a
Content-Type: multipart/alternative; boundary=b

--b
Content-Type: text/plain; charset=iso-8859-2
Content-Transfer-Encoding: quoted-printable

has=B3o
--b
Content-Type: text/html

<img src="cid:p1">
--b--
--a
Content-Type: image/png
Content-Id: <p1>
Content-Transfer-Encoding: base64

AAAA
--a
Content-Type: application/pdf
Content-Disposition: attachment; filename="a.pdf"

data
--a--
`, "\n", "\r\n")
	body := ParseBody([]byte(raw))
	if strings.TrimSpace(body.Text) != "hasło" || !strings.Contains(body.HTML, `src="data:image/png;base64,AAAA"`) || len(body.Files) != 1 || body.Files[0].Name != "a.pdf" {
		t.Errorf("%+v", body)
	}
	for _, bad := range []string{"", "no header at all", "Content-Type: multipart/mixed; boundary=x\r\n\r\n--x\r\nbroken", "Content-Type: text/plain; charset=nope\r\n\r\nhi"} {
		ParseBody([]byte(bad)) // must not panic
	}
}
