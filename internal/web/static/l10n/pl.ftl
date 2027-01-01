# Polskie teksty strony. Składnia: https://projectfluent.org
# NUM() zapisuje liczbę tak samo jak listy.

## Grupy i foldery
group-patterns = Wzorce
group-people = Ludzie
group-protected = Chronione
group-suspicious = Podejrzane
group-mixed = Mieszane
group-single = Pojedyncze
group-spam = Spam
kind-Patterns = Wzorce
kind-People = Ludzie
kind-Suspicious = Podejrzane
kind-Security = Bezpieczeństwo
kind-HR = Praca
kind-Bank = Bank
kind-Health = Zdrowie
kind-Government = Urzędy
kind-School = Szkoła
role-sent = Wysłane
role-drafts = Szkice
role-archive = Archiwum
role-trash = Kosz
whole-inbox = Cała skrzynka
unread = Nieprzeczytane
starred = Z gwiazdką
unsubscribe = Wypisz się
rules = Reguły
undo-log = Historia zmian
settings = Ustawienia
folders = Foldery
checked = Sprawdzono { $at }

## Wspólne
search = Szukaj
groups = Grupy
mails = Wiadomości
all-groups = Wszystkie grupy
all-mails = Wszystkie wiadomości
search-none = Nic nie znaleziono
show-more = Pokaż więcej
shown = { NUM($n) } z { NUM($total) }
loading = Wczytywanie
nav-mail = Poczta
nav-tools = Narzędzia
list = Lista
mail = Wiadomość
close = Zamknij
more = Więcej
back = Wróć
undo = Cofnij
save = Zapisz
saved = Zapisano
add = Dodaj
edit = Edytuj
remove = Usuń
remove-item = Usuń { $item }
archive-always-off = Archiwizuj zawsze jest włączone: kliknij, aby usunąć regułę
keep-always-off = Zawsze zostawiaj jest włączone: kliknij, aby usunąć regułę
rule-cleared = Reguła usunięta
removed = Usunięto
account = Konto
all-accounts = Wszystkie
sort-up = Sortuj rosnąco
sort-down = Sortuj malejąco
always-on = Zawsze włączone
hint-text = Wszystkie wiadomości, z każdej grupy i z Twoich folderów. Tylko spam jest osobno: ma własną grupę.
hint-ok = OK
hint-stars = { $n ->
    [one] { $n } wiadomość z gwiazdką
    [few] { $n } wiadomości z gwiazdką
   *[other] { $n } wiadomości z gwiazdką
}
hint-stars-text = Archiwizacja zostawia je w skrzynce. Przejrzyj je: załatw sprawę, potem usuń gwiazdkę.
hint-review = Przejrzyj
hint-later = Nie teraz
stars-new = Dodawanie gwiazdek
stars-new-about = Wyłączone pomaga utrzymać pustą skrzynkę: gwiazdki można tylko usuwać. Gwiazdki z innych programów nadal tu widać.
stars-keep = Zostawiaj wiadomości z gwiazdką w skrzynce
stars-keep-about = Reguły i Archiwizuj ich nie przenoszą.

## Listy
col-sender = Nadawca
col-pattern = Wzorzec
col-example = Przykład
col-reason = Powód
col-check = Ocena
col-latest = Ostatni
col-mails = Maile
col-from = Od
col-subject = Temat
col-date = Data
col-rule = Reguła
col-action = Akcja
col-when = Kiedy
maybe-good = Może dobry
no-sender = Brak nadawcy
no-subject = Brak tematu
risky = Ryzyko
senders = Nadawcy
group = Grupa

## Akcje
write = Napisz
scan = Sprawdź pocztę
archive = Archiwizuj
archive-always = Zawsze archiwizuj
archive-once = Archiwizuj raz
keep-always = Zawsze zostawiaj
keep = Zostaw
delete = Usuń
star = Dodaj gwiazdkę
star-off = Usuń gwiazdkę
mark-read = Oznacz jako przeczytane
mark-unread = Oznacz jako nieprzeczytane
not-spam = To nie spam
move-to-inbox = Przenieś do skrzynki
all-to-spam = Przenieś wszystko do spamu
all-to-spam-ask = { $n ->
    [one] Przenieść { NUM($n) } podejrzaną wiadomość do spamu? Najpierw sprawdź listę. Możesz to cofnąć.
    [few] Przenieść { NUM($n) } podejrzane wiadomości do spamu? Najpierw sprawdź listę. Możesz to cofnąć.
   *[many] Przenieść { NUM($n) } podejrzanych wiadomości do spamu? Najpierw sprawdź listę. Możesz to cofnąć.
}
all-to-trash = Przenieś wszystko do kosza
all-to-trash-ask = { $n ->
    [one] Przenieść { NUM($n) } podejrzaną wiadomość do kosza? Najpierw sprawdź listę. Możesz to cofnąć.
    [few] Przenieść { NUM($n) } podejrzane wiadomości do kosza? Najpierw sprawdź listę. Możesz to cofnąć.
   *[many] Przenieść { NUM($n) } podejrzanych wiadomości do kosza? Najpierw sprawdź listę. Możesz to cofnąć.
}
safe-move = Bezpieczne: przenieś do innej grupy
select = Zaznacz
search-clear = Wyczyść wyszukiwanie
log-empty = Nie ma czego cofnąć
show = Pokaż
shortcuts = Skróty klawiszowe
key-next = Następna wiadomość
key-prev = Poprzednia wiadomość
key-open = Otwórz wiadomość
key-read = Przeczytana lub nie
selected = Zaznaczono { NUM($n) }
select-all = Zaznacz wszystko
change-group = Zmień grupę
sender-ok = Nadawca jest OK
not-person = To nie człowiek
show-group = Pokaż grupę
load-images = Wczytaj obrazy
reply = Odpowiedz
reply-all = Odpowiedz wszystkim
forward = Przekaż dalej
forwarded = Przekazana wiadomość
print = Drukuj
sending-now = Wysyłanie…
send-stopped = Nie wysłano
send-late = Za późno, wiadomość jest już wysłana
write-on = Otwórz wiadomość
signature = Podpis
signature-about = Sheaf dodaje go na końcu nowych wiadomości, odpowiedzi i przekazanych wiadomości z tego konta. W każdej wiadomości możesz go zmienić.
srv-already-sending = Ta wiadomość jest już wysyłana
mail-content = Treść wiadomości

## Wyniki
done-archived = { NUM($n) } w archiwum
done-deleted = { NUM($n) } w koszu
done-spam = { NUM($n) } w spamie
done-kept = { $n ->
    [one] { NUM($n) } została
    [few] { NUM($n) } zostały
   *[many] { NUM($n) } zostało
}
done-back = { $n ->
    [one] { NUM($n) } wróciła
    [few] { NUM($n) } wróciły
   *[many] { NUM($n) } wróciło
}
done-lost = nie znaleziono { NUM($n) }
done-new = { $n ->
    [one] { NUM($n) } nowa
    [few] { NUM($n) } nowe
   *[many] { NUM($n) } nowych
}
done-inbox = { NUM($n) } w skrzynce
none-archived = Nic nie zarchiwizowano. Wiadomości z gwiazdką i podejrzane zostają.
none-deleted = Nic nie usunięto. Wiadomości z gwiazdką zostają.
none-spam = Nic nie przeniesiono. Wiadomości z gwiazdką zostają.
offline = Aplikacja nie działa. Uruchom ją ponownie.
none-held = { $n ->
    [one] Nic nie zarchiwizowano. { NUM($n) } wiadomość jest w folderze, który zachowuje pocztę.
    [few] Nic nie zarchiwizowano. { NUM($n) } wiadomości są w folderach, które zachowują pocztę.
   *[many] Nic nie zarchiwizowano. { NUM($n) } wiadomości jest w folderach, które zachowują pocztę.
}
no-new = Brak nowych wiadomości

## Edytor wzorców
make-pattern = Utwórz wzorzec
make-click = Kliknij słowo, które może się zmieniać.
make-end = Dowolny tekst na końcu
make-all = Wszystko od tego nadawcy
make-count = { $total ->
    [one] { NUM($n) } z { NUM($total) } wiadomości
   *[other] { NUM($n) } z { NUM($total) } wiadomości
}
make-stays = { $n ->
    [one] { NUM($n) } wiadomość zostaje, bo ma słowo takie jak faktura, płatność lub kod:
    [few] { NUM($n) } wiadomości zostają, bo mają słowa takie jak faktura, płatność lub kod:
   *[many] { NUM($n) } wiadomości zostaje, bo mają słowa takie jak faktura, płatność lub kod:
}
make-spam-all = „Zawsze spam” obejmuje { NUM($n) }. W spamie te słowa się nie liczą.

## Spam, który zawsze trafia do kosza
sweep = Zawsze usuwaj
sweep-sender = Ten adres
sweep-domain = Ta domena
sweep-name = Ta nazwa
sweep-any = Każdy nadawca
sweep-all = Dowolny temat
sweep-note = Tylko w folderze ze spamem. Trafia do kosza przy każdym sprawdzaniu poczty i możesz to cofnąć.

## Pisanie
draft-saved = Zapisano wersję roboczą
draft-saving = Zapisywanie…
draft-saved-at = Zapisano { $time }
attach = Dołącz pliki
discard = Odrzuć
files-big = Pliki są za duże. Limit to 20 MB
discard-ask = Odrzucić tę wiadomość?
sent = Wysłano
send = Wyślij
to = Do
text = Treść

## Wypisywanie
unsub-mail = Wypisz się mailem
unsub-page = Otwórz stronę wypisu
unsub-ask = Nadawca { $who } nie jest zweryfikowany. Wypisanie się może zdradzić spamerowi, że czytasz tę wiadomość. Kontynuować?
unsub-finish = Dokończ na stronie. Jeśli nie działa, użyj linku w wiadomości.
leave-archive = Archiwizuj wszystko od tego nadawcy
leave-delete = Usuń wszystko od tego nadawcy
unsub-left = Wypisano mnie: usuń z listy
still-writes = Nadal pisze
col-last = Ostatnia wiadomość
unsub-done = Wypisano

## Reguły
rules-own = Twoje reguły
rules-none = Nie masz jeszcze własnych reguł
rules-built = Grupy
rules-reset = Przywróć wszystkie domyślne
rules-reset-ask = Przywrócić domyślne ustawienia wszystkich wbudowanych reguł?
rules-reset-done = Wszystkie reguły są znów domyślne
rule-all = Użyj dla wszystkich kont
rule-reset = Przywróć domyślne
rule-reset-done = { $name }: ustawienia są znów domyślne
rule-off = Wyłączone
rule-added = dodano { NUM($n) }
rule-excluded = wykluczono { NUM($n) }
rule-also = Także
rule-except = Oprócz
rule-people-also = Zawsze człowiek
rule-people-except = Nigdy człowiek
rule-suspicious-also = Zawsze podejrzane
rule-suspicious-except = Zaufane
rule-hint-sender = adres lub domena
rule-hint-any = adres, domena lub słowo z tematu
about-People = Nazwa pasuje do adresu albo to odpowiedź
about-Security = Kody logowania, hasła, nowe logowania
about-HR = Paski płacowe, umowy, rekrutacja, rozmowy o pracę, narzędzia kadrowe
about-Bank = Banki i usługi płatnicze
about-Health = Lekarze, przychodnie, ubezpieczenia
about-Government = Urzędy i podatki
about-School = Szkoły i uczelnie
about-Suspicious = Wygląda na fałszywe lub nadawca nie przeszedł kontroli
about-Spam = Zostaje w folderze ze spamem
about-Patterns = Wiadomości z takimi samymi słowami w tytule
about-Protected = Poczta bezpieczna od reguł i spamu. Zawiera te grupy
about-Mixed = Kilka wiadomości od nadawcy, bez wzorca
about-Single = Jedna wiadomość od nadawcy
order-move = Przenieś: { $name }
order-tip = Przeciągnij, aby przenieść, albo użyj klawiszy w górę i w dół
did-archived = Archiwum
did-deleted = Kosz
did-spam = Spam

## Ustawienia: konta
tab-accounts = Konta
add-account = Dodaj konto
account-added = Dodano konto
add-demo = To jest demo. Zatrzymaj je i uruchom ./sheaf
checking = Sprawdzanie
address = Adres
password = Hasło
name = Nazwa
type = Rodzaj
work = Praca
private = Prywatne
incoming = Poczta przychodząca (IMAP)
outgoing = Poczta wychodząca (SMTP)
server = Serwer
user = Użytkownik
security = Szyfrowanie
port = Port
looking = Szukam ustawień
no-microsoft = Konta Microsoft wymagają logowania w przeglądarce. To jeszcze nie działa.
from-provider = Ustawienia od Twojego dostawcy.
from-mozilla = Ustawienia z listy Mozilli.
from-dns = Ustawienia z DNS.
from-guess = Ten serwer jest zgadnięty.
folder-rules = Foldery z regułami archiwizacji
folder-archive = Folder archiwum
folder-spam = Folder spamu
your-name = Twoje imię i nazwisko
your-address = Twój adres
account-remove-ask = Usunąć konto { $name } z tego urządzenia? Znikną też jego reguły, historia zmian i hasło. Wiadomości zostają na serwerze.
account-remove-last-ask = Usunąć konto { $name } z tego urządzenia? Znikną też jego reguły, historia zmian i hasło. To ostatnie konto, więc znikną też wspólne reguły. Wiadomości zostają na serwerze.
help-app = Zwykłe hasło tu nie działa. Utwórz hasło aplikacji (dodatkowe hasło dla tego programu):
help-gmail = Zwykłe hasło tu nie działa. Włącz weryfikację dwuetapową, a potem utwórz hasło aplikacji (dodatkowe hasło dla tego programu):
help-yahoo = Zwykłe hasło tu nie działa. Utwórz hasło aplikacji (dodatkowe hasło dla tego programu) w ustawieniach bezpieczeństwa konta.
help-gmx = Najpierw włącz IMAP w ustawieniach poczty.
help-wp = Najpierw włącz IMAP w ustawieniach poczty (Ustawienia, IMAP/POP). Przy logowaniu dwuetapowym utwórz hasło dla programów pocztowych:
help-probably = Zwykłe hasło prawdopodobnie tu nie działa. Utwórz hasło aplikacji (dodatkowe hasło dla tego programu) u swojego dostawcy.
help-normal = Użyj zwykłego hasła do poczty. Jeśli nie działa, dostawca może wymagać hasła aplikacji (dodatkowego hasła dla tego programu).

## Ustawienia: wygląd
tab-layout = Wygląd
theme = Motyw
theme-dark = Ciemny
theme-light = Jasny
theme-system = Jak w systemie
density = Wiersze
density-normal = Zwykłe
density-compact = Zwarte
size = Rozmiar tekstu
size-normal = Zwykły
size-large = Duży
reader = Otwarta wiadomość
reader-beside = Obok listy
reader-full = Pełna szerokość
start = Strona startowa

## Ustawienia: język
tab-language = Język
language = Język
language-about = Wiadomości zostają w swoim języku.
language-auto = Jak w przeglądarce

## Powody z serwera
srv-unreadable = Adres nadawcy jest nieczytelny lub jest ich więcej niż jeden
srv-dmarc = Nadawca nie przeszedł kontroli serwera poczty (DMARC)
srv-provider-spam = Dostawca poczty uznał to za spam, a nadawca jest nowy
srv-name-address = Nazwa pokazuje inny adres: { $address }
srv-alphabets = Domena miesza dwa alfabety
srv-domain-like = Domena { $domain } przypomina { $other }
srv-name-brand = Nazwa mówi { $brand }, ale domena to { $domain }
srv-name-from = Ta sama nazwa zwykle pisze z { $domain }
srv-scam = Wygląda na oszustwo: { $list }
srv-on-list = Na Twojej liście
srv-good = Ten nadawca pisze też do Twojej skrzynki
srv-sign-user = Twoja nazwa użytkownika
srv-sign-code = losowy kod
srv-sign-address = losowy adres
srv-sign-letters = podmienione litery
srv-sign-money = słowa o pieniądzach lub nagrodzie
srv-sign-reply = pusta odpowiedź
srv-sign-coins = kwota w bitcoinach
srv-sign-misfit = nazwa nie pasuje do adresu
srv-sign-bait = fałszywa przesyłka lub wiadomość
srv-sign-capitals = nazwa wielkimi literami
srv-selected = Zaznaczone wiadomości
srv-any-sender = Każdy nadawca

## Postęp z serwera
srv-connecting = łączenie
srv-reading = czytanie nowych wiadomości, { $n } z { $total }
srv-archiving = archiwizowanie, { $n } z { $total }
srv-deleting = usuwanie, { $n } z { $total }
srv-spamming = przenoszenie do spamu, { $n } z { $total }
srv-restoring = przywracanie wiadomości: { $n }
srv-links = szukanie linków do wypisu w spamie

## Błędy z serwera
srv-busy = Sheaf sprawdza teraz pocztę. Spróbuj za chwilę
srv-stale = Lista zmieniła się w międzyczasie. Spróbuj ponownie
srv-setting = Nieznane ustawienie
srv-keyring-read = nie można odczytać zapisanego hasła: { $why }
srv-keyring-save = nie można zapisać hasła: { $why }
srv-keyring-left = konto usunięto, ale jego hasło jest nadal zapisane: { $why }
srv-required = serwer, nazwa użytkownika i hasło są wymagane
srv-server-bad = nazwa serwera lub port są nieprawidłowe
srv-type-bad = konto musi być służbowe lub prywatne
srv-tls = połączenie musi używać TLS lub STARTTLS
srv-known = to konto jest już na liście
srv-no-sending = Odbieranie działa. Wysyłanie nie działa: { $why }
srv-account = nieznane konto
srv-stopped = Sprawdzanie poczty zostało przerwane
srv-not-allowed = ta grupa nie pozwala na tę akcję
srv-folders-differ = Spam, archiwum i skrzynka muszą być różnymi folderami
srv-address-bad = Adres jest nieprawidłowy
srv-no-settings = Nie znaleziono ustawień. Wpisz serwer samodzielnie
srv-your-address = Twój adres jest nieprawidłowy
srv-smtp-bad = Serwer SMTP jest nieprawidłowy
srv-set-address = Najpierw ustaw swój adres w zakładce Konta
srv-this-address = Ten adres jest nieprawidłowy: { $address }
srv-add-address = Dodaj adres
srv-not-draft = Ta wiadomość nie jest wersją roboczą
srv-draft-file = Brakuje pliku ze starej wiadomości
srv-files-big = Pliki są za duże. Limit to 20 MB
srv-no-drafts = To konto nie ma folderu na wersje robocze
srv-draft-not-saved = Nie zapisano wersji roboczej: { $why }
srv-too-big = wiadomość jest za duża dla tego serwera
srv-draft-left = Wysłano, ale wersja robocza nadal istnieje
srv-draft-old = Zapisano, ale stara wersja robocza nadal istnieje
srv-not-sent = Nie wysłano: { $why }
srv-no-link = Ta wiadomość nie ma linku do wypisu
srv-not-verified = Ten nadawca nie jest zweryfikowany
srv-unsub-address = Adres do wypisu jest nieprawidłowy
srv-unsub-said = Wypisanie nie powiodło się, odpowiedź serwera: { $why }
srv-unsub-failed = Wypisanie nie powiodło się: { $why }
srv-not-public = tego adresu nie ma w publicznym internecie
srv-group = Nieznana grupa
srv-no-mail = W skrzynce nie ma wiadomości z tego adresu
srv-action = Nieznana akcja
srv-rule = Nieznana reguła
srv-suspicious-on = Reguły „Podejrzane” nie można wyłączyć
srv-starred-list = Reguła „Z gwiazdką” nie ma listy
srv-enter = Wpisz adres lub domenę
srv-short = Wpisz co najmniej 3 znaki
srv-gone = Tej wiadomości już tu nie ma
srv-no-trash = to konto nie ma kosza, więc nic nie usunięto
srv-no-spam = to konto nie ma folderu spamu, więc nic nie przeniesiono
srv-login = logowanie nie powiodło się
srv-dropped = serwer poczty przerwał połączenie podczas logowania. Aplikacja spróbuje ponownie przy następnym sprawdzaniu
srv-login-why = logowanie nie powiodło się: { $why }
srv-security = nieznany rodzaj szyfrowania { $name }
srv-connect = nie można połączyć się z { $server }: { $why }
srv-unsafe = ten serwer nie obsługuje MOVE ani UIDPLUS, więc bezpieczne przenoszenie nie jest możliwe
srv-archive-missing = folder archiwum { $name } nie istnieje
srv-archive-create = nie można utworzyć folderu archiwum: { $why }
srv-not-confirmed = serwer nie potwierdził kopii, więc wiadomości zostają na miejscu
srv-smtp-login = logowanie SMTP nie powiodło się: { $why }
srv-no-tls = brak logowania bez TLS
srv-pattern-empty = Wzorzec jest pusty
srv-pattern-end = Użyj dowolnego tekstu najwyżej 3 razy, ze słowami pomiędzy
srv-pattern-word = Zostaw co najmniej jedno słowo
all = Wszystkie
read-all = Oznacz wszystko jako przeczytane
done-read = Oznaczono jako przeczytane: { NUM($n) }
archive-later = Archiwizuj po kilku dniach
after-days = Po { NUM($n) } dniach
rule-drop = Usuń regułę
rules-archive = Zawsze archiwizuj
rules-later = Archiwizuj później
rules-delete = Zawsze usuwaj
rules-group = Grupy
rules-keep = Zostaw
rules-sender = Nadawcy
rules-left = Wypisane
rules-folder = Reguły wyłączone
rules-built-note = Reguły nie przenoszą poczty, która tak wygląda. W grupie jest tylko to, co do niej dodasz. Kliknij nazwę, aby zobaczyć więcej.
rule-new = Nowa reguła
rule-word = Nadawca lub temat
rule-not = Nie { $name }
rule-left = Wypisano
rule-folder = Bez reguł archiwum
rule-when = Kiedy
rule-at-once = Od razu
rule-now = Pasujące wiadomości: { NUM($n) }. Po zapisaniu trafią do archiwum. Możesz to cofnąć.
rule-now-spam = Pasujące wiadomości w spamie: { NUM($n) }. Po zapisaniu trafią do kosza. Możesz to cofnąć.
rule-safe = Tylko wiadomości z grupy Wzorce. Oznaczone gwiazdką, chronione i osobiste zostają.
col-for = Dla
terms-more = +{ NUM($n) } więcej
terms-checks = Sprawdza
terms-subject = Tekst w temacie
terms-domains = Domena nadawcy
terms-names = Nazwa adresu, przed @
terms-brands = Często podrabiane marki
terms-robots = Nazwy adresów automatów: nigdy osoba
check-people-1 = Nazwa pasuje do adresu, jak „Anna Nowak” i a.nowak@, albo wiadomość jest odpowiedzią (Re:)
check-people-2 = Adres nie należy do automatu, sklepu ani systemu rekrutacji, a wiadomość nie jest newsletterem
check-suspicious-1 = Serwer poczty nie potwierdził nadawcy (DMARC)
check-suspicious-2 = Brak adresu nadawcy albo jest ich kilka
check-suspicious-3 = Dostawca poczty uważa to za spam, a nadawca jest nowy
check-suspicious-4 = Nazwa pokazuje inny adres
check-suspicious-5 = Domena miesza dwa alfabety
check-suspicious-6 = Domena lub nazwa udaje markę
check-suspicious-7 = Domena lub nazwa udaje nadawcę, którego znasz
check-suspicious-8 = Tekst wygląda na oszustwo: nagrody, ukryte słowa, dziwne adresy
srv-days = Podaj od 1 do 3650 dni
thread = Rozmowa
thread-to = Do { $name }
hole-number = liczba
hole-tip-number = Liczba
hole-date = data
hole-tip-date = Data
hole-name = nazwa
hole-tip-name = Użytkownik lub społeczność
hole-link = link
hole-tip-link = Link do strony
hole-branch = gałąź
hole-tip-branch = Gałąź kodu
hole-id = ID
hole-tip-id = Identyfikator lub kod
hole-value = wartość
hole-tip-value = Zmienna wartość: liczba, data, nazwa, link lub ID
hole-word = słowo
hole-tip-word = Dokładnie jedno słowo
hole-text = tekst
hole-tip-text = Dowolna liczba słów
spam-always = Zawsze spam
rules-spam = Zawsze spam
rule-to-spam = Pasujące wiadomości: { NUM($n) }. Po zapisaniu trafią do spamu. Możesz to cofnąć.
spam-always-off = Zawsze spam jest włączone: kliknij, aby usunąć regułę
hole-others = cała reszta
hole-tip-others = Wiadomości tego nadawcy bez własnego wzorca. Nie ma tu wiadomości ze słowami takimi jak faktura, błąd lub kod. Przykłady

none-filed = Nic nie przeniesiono. Wiadomości z gwiazdką zostają.
done-held = W swoich folderach zostają: { NUM($n) }
srv-folder-missing = folder { $name } nie istnieje
srv-folder-choose = Wybierz folder tego konta
queue-wait = Czeka wiadomości: { NUM($n) }
queue-rules = Reguły do usunięcia: { NUM($n) }
done-grouped = Nadawcy w nowej grupie: { NUM($n) }
done-rules = Usunięte reguły: { NUM($n) }
queue-busy = Przenoszę: { NUM($n) }…
queue-off = Nic nie zmieniono
working = Pracuję…
srv-rule-later = Reguła jest zapisana. Wiadomości przejdą przy następnym sprawdzaniu
cancel = Anuluj
folder-name = Nazwa folderu
srv-folder-name = Ta nazwa folderu jest niedozwolona
srv-folder-taken = Folder o tej nazwie już istnieje
srv-folder-full = W tym folderze nadal jest poczta, więc folder zostaje
srv-folder-parent = Najpierw usuń foldery w środku
srv-refused = serwer poczty odmówił: { $why }
all-in-folder = Wszystkie wiadomości są w folderze { $name }
ctx-open = Otwórz
ctx-from = Znajdź pocztę z tego adresu
ctx-copy = Kopiuj adres
ctx-copied = Skopiowano adres
me = mnie
to-names = do: { $names }
details = Szczegóły
copied = Skopiowano
copy-id = Kopiuj ID wiadomości
answers-away = Odpowiedzi idą do innej domeny: { $list }
reply-to = Odpowiedź do
place = Miejsce
this-sender = Ten nadawca
sender-mails = Wiadomości: { NUM($n) }, nieprzeczytane: { NUM($fresh) }
mail-size = Rozmiar
mail-list = Lista mailingowa
sent-by = Wysłano przez
signed-by = Podpis
checks = Kontrole serwera
mail-id = ID wiadomości
n-files = { $n ->
    [one] { NUM($n) } plik
    [few] { NUM($n) } pliki
   *[many] { NUM($n) } plików
}
cc = DW
bcc = UDW
place-inbox = Odebrane
spam-once = Spam raz
ban = Zawsze spam, cały nadawca
ban-text = Wiadomości od { $sender }: { NUM($n) }. Trafią do spamu, tak jak wszystkie nowe. Grupy: { $groups }.
queue-late = Serwer kończy poprzednie kliknięcia. Zostało: { NUM($n) }…
ban-many = Cała poczta nadawców ({ NUM($n) }) trafi do spamu, tak jak każda nowa, także z innych grup.
ban-note = Chronione wiadomości, kody logowania, wiadomości o haśle i te z gwiazdką zostają. Regułę możesz usunąć w Regułach.
srv-own-sender = To jest Twój własny adres
always = zawsze
kinds-show = Pokaż rodzaje
kinds-hide = Ukryj rodzaje
srv-sign-school = zagraniczna szkoła
write-to = Napisz nową wiadomość
address-menu = Działania dla { $addr }
send-similar = Wyślij podobną
draft-mark = Wersja robocza, nie wysłano
copy-of = Kopia Twojej wiadomości z { $date }
col-used = Ostatnio
used-never = jeszcze nie
used-tip = { $date }, łącznie wiadomości: { NUM($n) }
rule-edit = Edytuj regułę
rule-edit-note = Zmiana działa na pocztę, która jest teraz w skrzynce, i na nową. Przeniesiona poczta zostaje na miejscu.
pattern-put = Dodaj
rule-one-only = To działanie jest dla jednego adresu. Domena ma ich więcej:

# The editor
preview = Podgląd
formatting = Formatowanie
fmt-bold = Pogrubienie
fmt-italic = Kursywa
fmt-chain = Link
fmt-heading = Nagłówek
fmt-bullets = Lista
fmt-numbers = Lista numerowana
fmt-quote = Cytat
copy-lost = Obrazy i tabele nie są kopiowane
copy-wait = Tworzę kopię
copy-files = Pliki nie są kopiowane
draft = Wersja robocza
draft-back = Wróć do pisania
draft-shrink = Zwiń wersję roboczą
mover-mail = Przenieś wiadomość
mover-draft = Przenieś wersję roboczą
mover-tip = Przeciągnij na inną stronę albo kliknij, aby zamienić miejscami
cut = Linia między wiadomością a wersją roboczą
cut-tip = Przeciągnij, aby zmienić rozmiar. Podwójne kliknięcie przywraca domyślny rozmiar i układ.
split = Szerokość listy
split-tip = Przeciągnij, aby zmienić szerokość. Podwójne kliknięcie przywraca domyślną.

# Protected groups of the user
group-new = Nowa grupa
group-new-dots = Nowa grupa…
group-edit = Nazwa i ikona
group-name = Nazwa
slash-group = Przy znaku "/" lub "\" niektórzy dostawcy poczty tworzą podfolder. Aby zamienić tę grupę na folder, trzeba będzie podać inną nazwę.
slash-folder = Przy znaku "/" lub "\" niektórzy dostawcy poczty tworzą podfolder. Sheaf przyjmie taką nazwę tylko dla folderu, który już masz.
group-make = Utwórz
group-made = Utworzono: { $name }
group-new-note = Potem dodaj nadawców, domeny lub słowa z tematu. Żadna reguła nie zarchiwizuje tych wiadomości.
group-new-with = Wiadomości od { $sender } trafią do tej grupy.
group-words = Nadawcy i słowa
group-remove = Usuń grupę
group-remove-ask = Usunąć „{ $name }”?
group-remove-note = Żadna wiadomość nie zostanie przeniesiona ani usunięta. Wiadomości wrócą do innych grup.
group-remove-rules = Usunięte zostaną też Twoje wpisy tej grupy: { NUM($n) }. Tego nie można cofnąć.
group-removed = Usunięto: { $name }
about-own = Brak nadawców i słów
icon = Ikona
srv-group-name = Wpisz nazwę
srv-group-long = Użyj nazwy do 30 znaków
srv-icon = Nieznana ikona
srv-name-used = Ta nazwa jest zajęta
srv-groups-many = Jest za dużo grup
icon-tag = Etykieta
icon-folder = Folder
icon-key = Klucz
icon-hr = Teczka
icon-bank = Bank
icon-health = Zdrowie
icon-gov = Urząd
icon-school = Szkoła
icon-g-house = Dom
icon-g-heart = Serce
icon-g-users = Rodzina
icon-g-baby = Dziecko
icon-g-paw-print = Zwierzę
icon-g-car = Samochód
icon-g-plane = Podróż
icon-g-train-front = Pociąg
icon-g-ticket = Bilet
icon-g-shopping-cart = Zakupy
icon-g-package = Paczka
icon-g-gift = Prezent
icon-g-utensils = Jedzenie
icon-g-wallet = Portfel
icon-g-receipt = Paragon
icon-g-shield = Ubezpieczenie
icon-g-file-text = Dokument
icon-g-hammer = Narzędzia
icon-g-server = Serwer
icon-g-code-xml = Kod
icon-g-globe = Internet
icon-g-phone = Telefon
icon-g-wifi = Wi-Fi
icon-g-zap = Energia
icon-g-gamepad-2 = Gry
icon-g-music = Muzyka
icon-g-film = Film
icon-g-camera = Aparat
icon-g-book-open = Książki
icon-g-dumbbell = Sport
icon-g-palette = Sztuka
icon-g-leaf = Przyroda
icon-g-bell = Dzwonek

# Folders become groups
shelve-count = Nowe foldery: { NUM($folders) }, wiadomości do przeniesienia: { NUM($n) }
shelve-do = Zrób to
shelve-busy = Przenoszę pocztę. Nie zamykaj tej strony.
shelve-failed = Przerwano
shelve-again = Możesz uruchomić to ponownie. Zacznie tam, gdzie przerwało.
srv-was-folder = Było w tym folderze
srv-folder-of = folder { $n } z { $total }
shelve-sure = Rozumiem, że moja poczta zostanie przeniesiona na serwerze

# Accounts
general = Ogólne
sending = Wysyłanie
look = Wygląd
reading = Czytanie
quick = Szybkie grupy na listach
quick-about = Ikony chronionych grup zastępują „Zmień grupę” w wierszach. Prawy przycisk nadal pokazuje wszystkie grupy.
ask-spam = Pytaj przed „Zawsze spam, cały nadawca”
ask-spam-about = Wyłączone: jedno kliknięcie przenosi do spamu całą pocztę nadawcy, także z innych grup. Chroniona zostaje.
keyboard = Klawiatura
servers = Ustawienia serwera
servers-auto = Znajdowane automatycznie
not-checked = Jeszcze nie sprawdzono
account-unread = Nieprzeczytane: { NUM($n) }
name-about = Widzisz ją tylko Ty, tutaj w Sheaf
account-remove = Usuń konto
account-remove-title = Usuń z tego komputera
account-remove-about = Znikną też reguły, dziennik cofania i hasło. Poczta zostaje na serwerze
folder-auto = Automatycznie
folder-archive-about = Tu trafia zarchiwizowana poczta
folder-spam-about = Sheaf pokazuje pocztę z tych folderów w Spamie
folder-rules-on = { NUM($n) } z { NUM($total) }
done-locked = Zostaje: { NUM($n) }, bo wyglądają na chronione
locked = Reguły nie przenoszą tylu z tych wiadomości: { NUM($n) }. Wyglądają na: { $kinds }
rule-auto = Wypełniaj tę grupę automatycznie
rule-auto-about = Pasująca poczta trafia do tej grupy. Gdy wyłączone, zostaje w innych grupach, a reguły i tak jej nie przenoszą.
rule-auto-on = automatycznie
srv-spam-folder = Ta wiadomość jest w folderze ze spamem
arrived = Nowe od ostatniej wizyty: { NUM($n) }
recent-above = Powyżej są nowe wiadomości

# Groups become folders
shelve-move = Poczta z każdej grupy trafi do jej folderu na serwerze. Zobaczysz to we wszystkich programach pocztowych.
shelve-new = Nowa poczta nadal trafi do skrzynki odbiorczej. Uruchom to ponownie, gdy zechcesz ją też przenieść.
shelve-undo = Żadna wiadomość nie zostanie usunięta. Dziennik pozwala cofnąć przeniesienie.
shelve-name = Folder dla: { $name }
shelve-tidy = Usuń stare foldery. Ich poczta trafi najpierw do skrzynki odbiorczej
shelve-none = Żadna grupa chroniona nie ma wiadomości
shelve-done = Gotowe. Przeniesione wiadomości: { NUM($n) }. Usunięte stare foldery: { NUM($folders) }.
shelve-filters = Sprawdź filtry u dostawcy poczty. Filtr, który używa usuniętego folderu, może przestać działać.

# Clean the undo log
log-size = Rozmiar na tym komputerze: { $size }
log-clean = Wyczyść dziennik
log-older = Starsze niż { NUM($n) } dni
log-all = Wszystko
log-count = Wpisy: { NUM($entries) }, wiadomości: { NUM($n) }
log-clean-note = Potem nie cofniesz tu tych przeniesień. Poczta zostanie na swoim miejscu, a reguły będą nadal działać.
log-clean-do = Wyczyść
log-cleaned = Usunięte wpisy: { NUM($n) }
srv-log-days = liczba dni jest błędna

# Close a mail that is not sent
leave-draft = Zapisać tę wiadomość jako wersję roboczą?
leave-changes = Zapisać zmiany w tej wersji roboczej?
leave-where = Trafi do wersji roboczych konta { $account }.
leave-gone = Bez zapisania tekst przepadnie.
leave-old = Bez zapisania zostanie ostatnia zapisana wersja.
leave-save = Zapisz wersję roboczą
leave-drop = Nie zapisuj
leave-stay = Pisz dalej
discard-trash = Zapisana wersja robocza trafi do kosza.

# Folders in the menu
tree-about = Foldery Twojego dostawcy poczty. Tutaj można je tylko czytać.
menu-lines = Pozycje w menu
spam-ours = Przeniesione przez Ciebie lub reguły ({ NUM($n) })
spam-ours-about = Pokaż też spam przeniesiony przez Ciebie lub regułę „Zawsze spam”
spam-our = Twoje
via-hidden = { $addr }, przez Ukryj mój adres email
real-sender = Prawdziwy nadawca
help-onet = Od 13 stycznia 2027 Onet wymaga hasła aplikacji (dodatkowego hasła dla tego programu). Jak je utworzyć:
help-interia = Najpierw włącz IMAP w ustawieniach poczty. Logowanie dwuetapowe musi być wyłączone, bo z nim Interia odrzuca programy pocztowe:
help-second = Użyj zwykłego hasła do poczty. Przy logowaniu dwuetapowym utwórz hasło aplikacji (dodatkowe hasło dla tego programu) w ustawieniach konta.
no-tuta = Tuta nie działa z innymi programami pocztowymi.
no-proton = Proton działa z innymi programami tylko przez płatny Bridge. Sheaf jeszcze go nie obsługuje.
updates = Aktualizacje
update-auto = Aktualizuj automatycznie
update-about = Sheaf raz dziennie sprawdza, czy jest nowa wersja. Po włączeniu także ją pobiera. Ty wybierasz, kiedy uruchomić ponownie. Po wyłączeniu powie o niej przycisk w prawym górnym rogu.
update-by-hand = Ten Sheaf nie może podmienić swojego pliku. Gdy pojawi się nowa wersja, przycisk w prawym górnym rogu otworzy stronę pobierania.
update-now = Masz wersję { $version }.
update-new = Pobierz Sheaf { $version }
update-page = Jest Sheaf { $version }. Otwórz stronę pobierania
update-loading = Pobieranie Sheaf { $version }
update-ready = Sheaf { $version } jest gotowy. Uruchom ponownie, aby go używać
update-wait = Sheaf uruchomi się ponownie, gdy zamkniesz wiadomość. Kliknij przycisk jeszcze raz, aby to zatrzymać
update-stopped = Bez ponownego uruchamiania
update-restart = Ponowne uruchamianie Sheaf…
restart = Uruchom ponownie
srv-update-get = Nie udało się pobrać nowej wersji. Spróbuj ponownie później
srv-update-restart = Nie udało się uruchomić nowej wersji. Sheaf zostaje bez zmian
safety = Bezpieczeństwo
sites = Ostrzegaj o niebezpiecznych stronach
sites-about = Po otwarciu wiadomości sprawdza jej linki. Listy pochodzą od CERT Polska, linii 165 tajwańskiej policji do walki z oszustwami i społeczności PhishDestroy. Sheaf pobiera całe listy. Żaden link ani dane z poczty nie opuszczają tego komputera.
sites-wait = Pobieranie list…
sites-now = Stron: { NUM($n) }, aktualizacja { $when }.
sites-old = Ostatnie pobieranie nie powiodło się. Sheaf spróbuje ponownie przy następnym sprawdzaniu.
site-bad = Niebezpieczna strona: { $list }. Jest na oficjalnej liście ostrzeżeń ({ $by }). Nie płać i nie podawaj hasła. Linki i pliki tej wiadomości są wyłączone.
site-odd = Uwaga: { $list } jest na społecznościowej liście stron wyłudzających dane ({ $by }). Taka lista czasem się myli. Sprawdź adres, zanim zapłacisz lub podasz hasło.
same = Te same foldery u dostawców
same-start = Ustaw
same-about = Na wszystkich kontach tworzy te same foldery, co grupy w Sheaf. Stare foldery znikają, a ich poczta trafia do skrzynki odbiorczej. Jeśli dostawca nie pozwala usunąć folderu, zostaje on pusty. Zobaczysz wszystkie kroki, zanim cokolwiek się przeniesie.
shelve-gmail = W Gmailu foldery to etykiety. Poczta dostaje etykietę i znika ze skrzynki odbiorczej.
shelve-old = Sheaf spróbuje usunąć: { $list }. Jeśli dostawca nie pozwala usunąć folderu, zostaje on pusty.
shelve-kept = Dostawca nie pozwala usunąć tych folderów, więc zostają puste: { $list }.
srv-folder-own = serwer poczty nie pozwala usunąć tego folderu
shelve-same = Wszystko jest już na miejscu. Cała poczta z Twoich grup jest w folderach tych grup.
folder-stuck = Dostawca ich nie usuwa, Sheaf je pomija: { $list }
same-file = Aktualizuj te foldery
same-file-about = Przy każdym sprawdzaniu Sheaf przenosi nową pocztę z Twoich grup do folderów tych grup. Opróżnia też foldery, których dostawca nie usuwa: inna poczta trafia do skrzynki odbiorczej. Dziennik zawiera każde przeniesienie.
shelve-ready = Gotowe
shelve-in = Na każdym koncie: { $list }
same-file-first = Najpierw użyj „Ustaw”. Potem Sheaf może przenosić nową pocztę do tych folderów przy każdym sprawdzaniu.
shelve-own = Poczta napisana przez Ciebie
find-go = Przejdź do
find-similar = Podobne
find-all-similar = Wszystkie podobne
find-recent = Ostatnie wyszukiwania
find-forget = Wyczyść
find-choose = wybór
find-open = otwórz
search-near = Żaden nadawca ani tytuł nie zawiera „{ $q }”. Te są podobne.
find-inside = Szukaj też w treści wiadomości
search-inside = Szukam w treści…
hit-text = w treści
hit-head = w nagłówkach
scan-start = Łączenie…
find-remove = Usuń „{ $q }”

## Empty pages
no-answer = { $n ->
    [one] Nie sprawdzono: { $name }
    [few] Nie sprawdzono { NUM($n) } kont
   *[other] Nie sprawdzono { NUM($n) } kont
}
try-again = Spróbuj ponownie
blank-all = Pokaż wszystkie konta
blank-inbox = Pusta skrzynka. Dobra robota
blank-inbox-name = Pusta skrzynka. Dobra robota, { $name }
blank-inbox-about = Każda wiadomość jest załatwiona. Teraz czas na coś przyjemnego.
blank-unread = Wszystko przeczytane
blank-unread-about = Nowa poczta pojawi się tutaj.
blank-starred = Nie ma już gwiazdek
blank-starred-about = Nic nie czeka na ponowne sprawdzenie.
blank-g1 = Nic nie wygląda podejrzanie
blank-g1-about = Sheaf sprawdza nową pocztę i odkłada tu fałszywych nadawców.
blank-g2 = Nic nie jest jeszcze chronione
blank-g2-about = Wybierz „Zmień grupę” przy ważnej wiadomości. Reguły już jej nie ruszą.
blank-kind = { $name }: na razie pusto
blank-kind-about = Wybierz „Zmień grupę” przy wiadomości, która tu pasuje. Nowa poczta od tego nadawcy też tu trafi.
blank-g3 = Nie ma teraz wzorców
blank-g3-about = Gdy wiadomości są podobne, Sheaf łączy je tutaj. Załatwisz je jednym kliknięciem.
blank-g4 = Nic nie jest pomieszane
blank-g4-about = Tu pojawiają się nadawcy, którzy piszą o różnych rzeczach.
blank-g5 = Nie ma pojedynczych wiadomości
blank-g5-about = Tu trafia nadawca, od którego masz tylko jedną wiadomość.
blank-g6 = Nikt na Ciebie nie czeka
blank-g6-about = Tu pojawia się poczta od prawdziwych ludzi.
blank-g7 = Nie ma spamu. Oby tak dalej
blank-g7-about = Tu trafia spam od dostawców poczty i z Twoich reguł.
blank-done = Ta grupa jest załatwiona
blank-done-about = Nie ma w niej już żadnej wiadomości.
blank-sent = Nie ma jeszcze wysłanych
blank-sent-about = Tu pojawi się poczta, którą wyślesz.
blank-drafts = Nie ma szkiców
blank-drafts-about = Tu czeka wiadomość, którą zaczniesz i zapiszesz.
blank-archive = Archiwum jest puste
blank-archive-about = Tu zostaje poczta z archiwum i nie przeszkadza.
blank-trash = Kosz jest pusty
blank-trash-about = Tu czeka usunięta poczta, aż dostawca ją skasuje.
blank-folder = Ten folder jest pusty
blank-folder-about = U dostawcy poczty nie ma w nim wiadomości.
blank-unsub = Nie ma się z czego wypisać
blank-unsub-about = Tu są nadawcy, którzy dają link do wypisania się.
blank-looking = Nadal szukam „{ $q }”
blank-looking-about = Nie ma tego w nadawcach ani tytułach. Serwery poczty szukają teraz w treści.
blank-search = Nie ma nic dla „{ $q }”
blank-search-about = Spróbuj innego słowa albo jego części. To wyszukiwanie pomija spam.
blank-search-spam = Nie ma spamu z „{ $q }”
blank-search-spam-about = Spróbuj innego słowa albo jego części.
blank-in-spam = Szukaj w spamie
blank-rules-about = Wybierz „zawsze” przy grupie, a Sheaf zapamięta to jako regułę.
blank-log-about = Tu widać każde przeniesienie poczty. Możesz je cofnąć.
blank-read = Nie udało się otworzyć wiadomości
mail-client = klient poczty
saved-file = Zapisano w folderze pobranych plików: { $name }
window = Okno
window-start = Uruchamiaj razem z komputerem
window-start-about = Sheaf uruchamia się w tle, gdy się zalogujesz.
window-keep = Działaj dalej po zamknięciu okna
window-keep-about = Sheaf dalej sprawdza pocztę. Otworzysz go znów z menu aplikacji.
srv-open-link = Nie można otworzyć tego linku
srv-save-file = Nie można zapisać pliku
tab-transfer = Transfer
export = Eksport
export-do = Eksportuj
export-about = Plik .sheaf z Twoimi ustawieniami, grupami i regułami. Zawiera adresy z reguł, ale nie wiadomości, konta ani hasła.
import = Import
import-do = Wybierz plik
import-about = Dodaje plik .sheaf do tego, co już masz. Najpierw zobaczysz zmiany.
import-part-settings = Ustawienia
import-part-groups = Chronione grupy i ich słowa
import-part-rules = Reguły
import-settings = Ustawienia, które się zmienią: { NUM($n) }
import-groups = Nowe grupy: { $list }
import-changed = Grupy, które się zmienią: { NUM($n) }
import-rules = Nowe reguły: { NUM($n) }
import-other = Reguły, które dostaną inne działanie: { NUM($n) }
import-spam = W tym reguły dla spamu: { NUM($n) }
import-skipped = Reguły, które tu nie pasują, więc Sheaf je pominie: { NUM($n) }
import-same = Nic nowego. Masz już to wszystko.
import-safe = Sheaf nigdy nie ostrzeże Cię przed tymi nadawcami: { $list }. Importuj to tylko, jeśli ufasz plikowi.
import-next = Reguły działają od następnego skanowania. Dziennik cofania może przenieść wiadomości z powrotem.
import-go = Importuj
import-done = Zaimportowano
srv-not-sheaf = To nie jest plik Sheaf
srv-new-sheaf = Ten plik wymaga nowszej wersji Sheaf
