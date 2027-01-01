# Texts of the page. Syntax: https://projectfluent.org
# NUM() writes a number the way the lists do.
# "srv-" texts come from the Go code. They must be the same as there.

## Groups and folders
group-patterns = Patterns
group-people = People
group-protected = Protected
group-suspicious = Suspicious
group-mixed = Mixed
group-single = Single
group-spam = Spam
kind-Patterns = Patterns
kind-People = People
kind-Suspicious = Suspicious
kind-Security = Security
kind-HR = Work
kind-Bank = Bank
kind-Health = Health
kind-Government = Government
kind-School = School
role-sent = Sent
role-drafts = Drafts
role-archive = Archive
role-trash = Trash
whole-inbox = Whole inbox
unread = Unread
starred = Starred
unsubscribe = Unsubscribe
rules = Rules
undo-log = Undo log
settings = Settings
folders = Folders
checked = Checked { $at }

## Common
search = Search
groups = Groups
mails = Mails
all-groups = All groups
all-mails = All mails
search-none = Not found
show-more = Show more
shown = { NUM($n) } of { NUM($total) }
loading = Loading
nav-mail = Mail
nav-tools = Tools
list = List
mail = Mail
close = Close
more = More
back = Back
undo = Undo
save = Save
saved = Saved
add = Add
edit = Edit
remove = Remove
remove-item = Remove { $item }
archive-always-off = Archive always is on: click to remove the rule
keep-always-off = Keep always is on: click to remove the rule
rule-cleared = Rule removed
removed = Removed
account = Account
all-accounts = All accounts
sort-up = Sort up
sort-down = Sort down
always-on = Always on
hint-text = All your mail, from every group and from your own folders. Only spam stays out: it has its own group.
hint-ok = OK
hint-stars = { $n ->
    [one] { $n } starred mail
   *[other] { $n } starred mails
}
hint-stars-text = Archive leaves them in your inbox. Review them: finish the mail, then remove the star.
hint-review = Review
hint-later = Not now
stars-new = Add new stars
stars-new-about = Off keeps the inbox empty: you can only remove stars. Stars from other mail apps still show here.
stars-keep = Keep starred mail in the inbox
stars-keep-about = Rules and Archive do not move it.

## Lists
col-sender = Sender
col-pattern = Pattern
col-example = Example
col-reason = Reason
col-check = Check
col-latest = Latest
col-mails = Mails
col-from = From
col-subject = Subject
col-date = Date
col-rule = Rule
col-action = Action
col-when = When
maybe-good = Maybe good
no-sender = No sender
no-subject = No subject
risky = Risky
senders = Senders
group = Group

## Actions
write = Write
scan = Scan
archive = Archive
archive-always = Archive always
archive-once = Archive once
keep-always = Keep always
keep = Keep
delete = Delete
star = Star
star-off = Remove star
mark-read = Mark read
mark-unread = Mark unread
not-spam = Not spam
move-to-inbox = Move to inbox
all-to-spam = Move all to spam
all-to-spam-ask = { $n ->
    [one] Move { NUM($n) } suspicious mail to spam? Check the list first. You can undo this.
   *[other] Move all { NUM($n) } suspicious mails to spam? Check the list first. You can undo this.
}
all-to-trash = Move all to trash
all-to-trash-ask = { $n ->
    [one] Move { NUM($n) } suspicious mail to trash? Check the list first. You can undo this.
   *[other] Move all { NUM($n) } suspicious mails to trash? Check the list first. You can undo this.
}
safe-move = Safe: move to another group
select = Select
search-clear = Clear the search
log-empty = Nothing to undo
show = Show
shortcuts = Keyboard shortcuts
key-next = Next mail
key-prev = Previous mail
key-open = Open mail
key-read = Read or unread
selected = { $n ->
    [one] { NUM($n) } selected
   *[other] { NUM($n) } selected
}
select-all = Select all
change-group = Change group
sender-ok = Sender is OK
not-person = Not a person
show-group = Show group
load-images = Load images
reply = Reply
reply-all = Reply all
forward = Forward
forwarded = Forwarded message
print = Print
sending-now = Sending…
send-stopped = Not sent
send-late = Too late, the mail is already sent
write-on = Open the mail
signature = Signature
signature-about = Sheaf adds it at the end of new mails, answers and forwarded mails from this account. You can change it in each mail.
srv-already-sending = This mail is already on its way
mail-content = Mail content

## Results
done-archived = { NUM($n) } archived
done-deleted = { NUM($n) } in trash
done-spam = { NUM($n) } in spam
done-kept = { NUM($n) } kept
done-back = { NUM($n) } put back
done-lost = { NUM($n) } not found
done-new = { $n ->
    [one] { NUM($n) } new mail
   *[other] { NUM($n) } new mails
}
done-inbox = { NUM($n) } moved to inbox
none-archived = Nothing archived. Starred and suspicious mail stays.
none-deleted = Nothing deleted. Starred mail stays.
none-spam = Nothing moved. Starred mail stays.
offline = The app is not running. Start it again.
none-held = { $n ->
    [one] Nothing archived. { NUM($n) } mail is in a folder that keeps its mail.
   *[other] Nothing archived. { NUM($n) } mails are in folders that keep their mail.
}
no-new = No new mail

## Pattern editor
make-pattern = Make a pattern
make-click = Click a word that can change.
make-end = Any text at the end
make-all = All mail from this sender
make-count = { $total ->
    [one] { NUM($n) } of { NUM($total) } mail
   *[other] { NUM($n) } of { NUM($total) } mails
}
make-stays = { $n ->
    [one] { NUM($n) } mail stays, because it has a word such as invoice, payment or code:
   *[other] { NUM($n) } mails stay, because they have words such as invoice, payment or code:
}
make-spam-all = "Spam always" takes { NUM($n) }. In spam, these words do not count.

## Spam that always goes to trash
sweep = Delete always
sweep-sender = This address
sweep-domain = This domain
sweep-name = This name
sweep-any = Any sender
sweep-all = Any subject
sweep-note = Only in the spam folder. It goes to trash at each scan, and you can undo it.

## Write
draft-saved = Draft saved
draft-saving = Saving…
draft-saved-at = Saved { $time }
attach = Attach files
discard = Discard
files-big = The files are too big. The limit is 20 MB
discard-ask = Discard this mail?
sent = Sent
send = Send
to = To
text = Text

## Unsubscribe
unsub-mail = Unsubscribe by mail
unsub-page = Open unsubscribe page
unsub-ask = { $who } is not verified. Unsubscribing can tell a spammer that you read this mail. Continue?
unsub-finish = Finish on the page. If it fails, use the link in the mail.
leave-archive = Archive all from this sender
leave-delete = Delete all from this sender
unsub-left = I unsubscribed: remove from the list
still-writes = Still writes
col-last = Last mail
unsub-done = Unsubscribed

## Rules
rules-own = Your rules
rules-none = No rules of your own yet
rules-built = Groups
rules-reset = Return all to default
rules-reset-ask = Return all built-in rules to default?
rules-reset-done = All rules are back to default
rule-all = Use for all accounts
rule-reset = Return to default
rule-reset-done = { $name } is back to default
rule-off = Off
rule-added = { NUM($n) } added
rule-excluded = { NUM($n) } excluded
rule-also = Also
rule-except = Except
rule-people-also = Always a person
rule-people-except = Never a person
rule-suspicious-also = Always suspicious
rule-suspicious-except = Trusted
rule-hint-sender = address or domain
rule-hint-any = address, domain or subject word
about-People = A name that fits the address, or an answer
about-Security = Login codes, passwords, new sign-ins
about-HR = Payslips, contracts, job applications, interviews, HR tools
about-Bank = Banks and payment services
about-Health = Doctors, clinics, insurance
about-Government = Authorities and tax
about-School = Schools and universities
about-Suspicious = Looks fake, or the sender check failed
about-Spam = Stays in the spam folder
about-Patterns = Mail with the same words in the title
about-Protected = Mail that is safe from rules and spam. These groups are inside it
about-Mixed = Several mails from a sender, with no pattern
about-Single = One mail from a sender
order-move = Move { $name }
order-tip = Drag to move, or use the up and down keys
did-archived = Archived
did-deleted = Deleted
did-spam = Spam

## Settings: accounts
tab-accounts = Accounts
add-account = Add account
account-added = Account added
add-demo = This is the demo. Stop it and run ./sheaf
checking = Checking
address = Address
password = Password
name = Name
type = Type
work = Work
private = Private
incoming = Incoming (IMAP)
outgoing = Outgoing (SMTP)
server = Server
user = User
security = Security
port = Port
looking = Looking for the settings
no-microsoft = Microsoft accounts need a browser sign-in. That does not work yet.
from-provider = Settings from your provider.
from-mozilla = Settings from the Mozilla list.
from-dns = Settings from DNS.
from-guess = This server is a guess.
folder-rules = Folders with archive rules
folder-archive = Archive folder
folder-spam = Spam folder
your-name = Your name
your-address = Your address
account-remove-ask = Remove { $name } from this device? Its rules, undo log and password go too. Mail stays on the server.
account-remove-last-ask = Remove { $name } from this device? Its rules, undo log and password go too. This is the last account, so shared rules go too. Mail stays on the server.
help-app = Your normal password does not work here. Create an app password (an extra password for this app):
help-gmail = Your normal password does not work here. Turn on 2-step verification, then create an app password (an extra password for this app):
help-yahoo = Your normal password does not work here. Create an app password (an extra password for this app) in your account security settings.
help-gmx = Switch on IMAP in the mail settings first.
help-wp = Switch on IMAP in the mail settings first (Ustawienia, IMAP/POP). With two-step login, create a password for mail programs:
help-probably = Your normal password probably does not work here. Create an app password (an extra password for this app) at your provider.
help-normal = Use your normal mail password. If it fails, your provider may need an app password (an extra password for this app).

## Settings: layout
tab-layout = Layout
theme = Theme
theme-dark = Dark
theme-light = Light
theme-system = Like the system
density = Rows
density-normal = Normal
density-compact = Compact
size = Text size
size-normal = Normal
size-large = Large
reader = Open mail
reader-beside = Beside the list
reader-full = Full width
start = Start page

## Settings: language
tab-language = Language
language = Language
language-about = Mails stay in their own language.
language-auto = Like the browser

## Reasons from the server
srv-unreadable = The sender address is not readable or there is more than one
srv-dmarc = The sender check of the mail server failed (DMARC)
srv-provider-spam = The mail provider calls it spam, and this sender is new
srv-name-address = The name shows a different address: { $address }
srv-alphabets = The domain mixes two alphabets
srv-domain-like = The domain { $domain } looks like { $other }
srv-name-brand = The name says { $brand }, but the domain is { $domain }
srv-name-from = The same name normally writes from { $domain }
srv-scam = Looks like a scam: { $list }
srv-on-list = On your list
srv-good = This sender also writes to your inbox
srv-sign-user = your user name
srv-sign-code = a random code
srv-sign-address = a random address
srv-sign-letters = trick letters
srv-sign-money = money or prize words
srv-sign-reply = an empty reply
srv-sign-coins = a sum of bitcoin
srv-sign-misfit = a name that does not fit the address
srv-sign-bait = a fake delivery or message
srv-sign-capitals = a name in capitals
srv-selected = Selected mails
srv-any-sender = Any sender

## Progress from the server
srv-connecting = connecting
srv-reading = reading { $n } of { $total } new mails
srv-archiving = archiving { $n } of { $total } mails
srv-deleting = deleting { $n } of { $total } mails
srv-spamming = moving to spam { $n } of { $total } mails
srv-restoring = putting back { $n } mails
srv-links = looking for unsubscribe links in spam

## Errors from the server
srv-busy = Sheaf checks your mail now. Try again in a moment
srv-stale = The list changed in the meantime. Try again
srv-setting = Unknown setting
srv-keyring-read = cannot read the saved password: { $why }
srv-keyring-save = cannot save the password: { $why }
srv-keyring-left = the account is removed, but its password is still saved: { $why }
srv-required = server, user name and password are required
srv-server-bad = the server name or the port is not valid
srv-type-bad = the account type must be work or private
srv-tls = the connection must use TLS or STARTTLS
srv-known = this account is already in the list
srv-no-sending = Reading works. Sending does not: { $why }
srv-account = unknown account
srv-stopped = The scan stopped
srv-not-allowed = this group does not allow that action
srv-folders-differ = Spam, archive and inbox must be different folders
srv-address-bad = The address is not valid
srv-no-settings = No settings found. Enter the server yourself
srv-your-address = Your address is not valid
srv-smtp-bad = The SMTP server is not valid
srv-set-address = Set your address in Accounts first
srv-this-address = This address is not valid: { $address }
srv-add-address = Add an address
srv-not-draft = This mail is not a draft
srv-draft-file = A file of the old mail is missing
srv-files-big = The files are too big. The limit is 20 MB
srv-no-drafts = This account has no drafts folder
srv-draft-not-saved = Draft not saved: { $why }
srv-too-big = the mail is too big for this server
srv-draft-left = Sent, but the draft is still there
srv-draft-old = Saved, but the old draft is still there
srv-not-sent = Not sent: { $why }
srv-no-link = This mail has no unsubscribe link
srv-not-verified = This sender is not verified
srv-unsub-address = The unsubscribe address is not valid
srv-unsub-said = Unsubscribe failed: the server said { $why }
srv-unsub-failed = Unsubscribe failed: { $why }
srv-not-public = the address is not on the public internet
srv-group = Unknown group
srv-no-mail = No mail from this address in the inbox
srv-action = Unknown action
srv-rule = Unknown rule
srv-suspicious-on = Suspicious can not be off
srv-starred-list = Starred has no list
srv-enter = Enter an address or a domain
srv-short = Use at least 3 characters
srv-gone = This mail is no longer here
srv-no-trash = this account has no trash folder, so nothing was deleted
srv-no-spam = this account has no spam folder, so nothing was moved
srv-login = login failed
srv-dropped = the mail server closed the connection during the login. The app tries again at the next scan
srv-login-why = login failed: { $why }
srv-security = unknown connection security { $name }
srv-connect = cannot connect to { $server }: { $why }
srv-unsafe = this server supports neither MOVE nor UIDPLUS, so a safe move is not possible
srv-archive-missing = the archive folder { $name } does not exist
srv-archive-create = cannot create an archive folder: { $why }
srv-not-confirmed = the server did not confirm the copy, so the mails stay in place
srv-smtp-login = SMTP login failed: { $why }
srv-no-tls = no login without TLS
srv-pattern-empty = The pattern is empty
srv-pattern-end = Use any text at most 3 times, with words between
srv-pattern-word = Keep at least one word
all = All
read-all = Mark all as read
done-read = { NUM($n) } marked as read
archive-later = Archive after some days
after-days = After { NUM($n) } days
rule-drop = Remove the rule
rules-archive = Archive always
rules-later = Archive later
rules-delete = Delete always
rules-group = Groups
rules-keep = Keep
rules-sender = Senders
rules-left = Unsubscribed
rules-folder = Rules off
rules-built-note = Rules do not move mail that looks like this. A group has only the mail that you put in it. Click a name to see more.
rule-new = New rule
rule-word = Sender or subject
rule-not = Not { $name }
rule-left = Unsubscribed
rule-folder = No archive rules
rule-when = When
rule-at-once = At once
rule-now = { NUM($n) } mails match now. They go to the archive when you save. You can undo it.
rule-now-spam = { NUM($n) } mails in spam match now. They go to trash when you save. You can undo it.
rule-safe = Only mail in Patterns. Starred, protected and personal mail stays.
col-for = For
terms-more = +{ NUM($n) } more
terms-checks = Checks
terms-subject = Text in the subject
terms-domains = Sender domain
terms-names = Address name, before the @
terms-brands = Brands that are often faked
terms-robots = Address names of machines: never a person
check-people-1 = The name fits the address, like "Anna Nowak" and a.nowak@, or the mail is an answer (Re:)
check-people-2 = The address is not from a machine, a shop or a job system, and the mail is not a newsletter
check-suspicious-1 = The mail server could not verify the sender (DMARC)
check-suspicious-2 = The sender address is missing, or there is more than one
check-suspicious-3 = The mail provider calls it spam, and the sender is new
check-suspicious-4 = The name shows a different address
check-suspicious-5 = The domain mixes two alphabets
check-suspicious-6 = The domain or the name copies a brand
check-suspicious-7 = The domain or the name copies a sender that you know
check-suspicious-8 = The text looks like a scam: prizes, hidden words, odd addresses
srv-days = Use 1 to 3650 days
thread = Conversation
thread-to = To { $name }
hole-number = number
hole-tip-number = A number
hole-date = date
hole-tip-date = A date
hole-name = name
hole-tip-name = A user or a community
hole-link = link
hole-tip-link = A web link
hole-branch = branch
hole-tip-branch = A code branch
hole-id = ID
hole-tip-id = An ID or a code
hole-value = value
hole-tip-value = A value that changes: number, date, name, link or ID
hole-word = word
hole-tip-word = Exactly one word
hole-text = text
hole-tip-text = Any number of words
spam-always = Spam always
rules-spam = Spam always
rule-to-spam = { NUM($n) } mails match now. They go to the spam folder when you save. You can undo it.
spam-always-off = Spam always is on: click to remove the rule
hole-others = all other mail
hole-tip-others = Mail from this sender without its own pattern. Mail with words such as invoice, failed or code is not in it. Examples

none-filed = Nothing moved. Starred mail stays.
done-held = { NUM($n) } stay in their folders
srv-folder-missing = the folder { $name } does not exist
srv-folder-choose = Choose a folder of this account
queue-wait = { $n ->
    [one] { NUM($n) } mail waits
   *[other] { NUM($n) } mails wait
}
queue-rules = { $n ->
    [one] { NUM($n) } rule to remove
   *[other] { NUM($n) } rules to remove
}
done-grouped = { $n ->
    [one] { NUM($n) } sender in a new group
   *[other] { NUM($n) } senders in a new group
}
done-rules = { $n ->
    [one] { NUM($n) } rule removed
   *[other] { NUM($n) } rules removed
}
queue-busy = Working on { NUM($n) }…
queue-off = Nothing changed
working = Working…
srv-rule-later = The rule is saved. The mails move at the next scan
cancel = Cancel
folder-name = Folder name
srv-folder-name = This folder name is not allowed
srv-folder-taken = There is already a folder with this name
srv-folder-full = There is still mail in this folder, so it stays
srv-folder-parent = Remove the folders inside it first
srv-refused = the mail server refused this: { $why }
all-in-folder = All mails are in the folder { $name }
ctx-open = Open
ctx-from = Find mail from this address
ctx-copy = Copy address
ctx-copied = Address copied
me = me
to-names = to { $names }
details = Details
copied = Copied
copy-id = Copy mail ID
answers-away = Answers go to another domain: { $list }
reply-to = Answers to
place = Place
this-sender = This sender
sender-mails = { NUM($n) } mails, { NUM($fresh) } unread
mail-size = Size
mail-list = Mailing list
sent-by = Sent through
signed-by = Signed by
checks = Server checks
mail-id = Mail ID
n-files = { $n ->
    [one] { NUM($n) } file
   *[other] { NUM($n) } files
}
cc = Cc
bcc = Bcc
place-inbox = Inbox
spam-once = Spam once
ban = Spam always, whole sender
ban-text = { $n ->
    [one] { NUM($n) } mail from { $sender } goes to spam, and all new mail too. Groups: { $groups }.
   *[other] { NUM($n) } mails from { $sender } go to spam, and all new mail too. Groups: { $groups }.
}
queue-late = The server still works on your clicks. { NUM($n) } to go…
ban-many = { $n ->
    [one] All mail of { NUM($n) } sender goes to spam, and all new mail too, also from other groups.
   *[other] All mail of { NUM($n) } senders goes to spam, and all new mail too, also from other groups.
}
ban-note = Mail in Protected, login codes, password mail and starred mail stay. You can remove the rule in Rules.
srv-own-sender = This is your own address
always = always
kinds-show = Show the kinds
kinds-hide = Hide the kinds
srv-sign-school = a foreign school
write-to = Write new mail
address-menu = Actions for { $addr }
send-similar = Send similar
draft-mark = Draft, not sent
copy-of = Copy of your mail from { $date }
col-used = Last used
used-never = not yet
used-tip = { $date }, { NUM($n) } mails in all
rule-edit = Edit rule
rule-edit-note = The change works on mail in the inbox now, and on new mail. Mail that already moved stays where it is.
pattern-put = Add
rule-one-only = This action works for one address. The domain has more:

# The editor
preview = Preview
formatting = Formatting
fmt-bold = Bold
fmt-italic = Italic
fmt-chain = Link
fmt-heading = Heading
fmt-bullets = List
fmt-numbers = Numbered list
fmt-quote = Quote
copy-lost = Pictures and tables are not copied
copy-wait = Making a copy
copy-files = Files are not copied
draft = Draft
draft-back = Back to the draft
draft-shrink = Make the draft small
mover-mail = Move the mail
mover-draft = Move the draft
mover-tip = Drag to another side, or click to swap
cut = Line between the mail and the draft
cut-tip = Drag to change the size. Double click resets the size and the places.
split = Width of the list
split-tip = Drag to change the width. Double click resets it.

# Protected groups of the user
group-new = New group
group-new-dots = New group…
group-edit = Name and icon
group-name = Name
slash-group = With "/" or "\", some mail providers make a subfolder. To turn this group into a folder, you will need another name.
slash-folder = With "/" or "\", some mail providers make a subfolder. Sheaf accepts it only for a folder that you already have.
group-make = Create
group-made = Created: { $name }
group-new-note = Next, add the senders, domains or subject words of this group. A rule never archives its mail.
group-new-with = Mail from { $sender } goes to this group.
group-words = Senders and words
group-remove = Remove group
group-remove-ask = Remove "{ $name }"?
group-remove-note = No mail is moved or deleted. Its mails go back to the other groups.
group-remove-rules = { NUM($n) } of your entries for this group are removed too. You cannot undo this.
group-removed = Removed: { $name }
about-own = No senders or words yet
icon = Icon
srv-group-name = Enter a name
srv-group-long = Use a name with at most 30 characters
srv-icon = Unknown icon
srv-name-used = This name is in use
srv-groups-many = There are too many groups
icon-tag = Tag
icon-folder = Folder
icon-key = Key
icon-hr = Briefcase
icon-bank = Bank
icon-health = Health
icon-gov = Government
icon-school = School
icon-g-house = Home
icon-g-heart = Heart
icon-g-users = Family
icon-g-baby = Child
icon-g-paw-print = Pet
icon-g-car = Car
icon-g-plane = Travel
icon-g-train-front = Train
icon-g-ticket = Ticket
icon-g-shopping-cart = Shopping
icon-g-package = Parcel
icon-g-gift = Gift
icon-g-utensils = Food
icon-g-wallet = Wallet
icon-g-receipt = Receipt
icon-g-shield = Insurance
icon-g-file-text = Document
icon-g-hammer = Tools
icon-g-server = Server
icon-g-code-xml = Code
icon-g-globe = Web
icon-g-phone = Phone
icon-g-wifi = Wi-Fi
icon-g-zap = Energy
icon-g-gamepad-2 = Games
icon-g-music = Music
icon-g-film = Film
icon-g-camera = Camera
icon-g-book-open = Books
icon-g-dumbbell = Sport
icon-g-palette = Art
icon-g-leaf = Nature
icon-g-bell = Bell

# Folders become groups
shelve-count = New folders: { NUM($folders) }, mails to move: { NUM($n) }
shelve-do = Do it
shelve-busy = Moving your mail. Keep this page open.
shelve-failed = It stopped
shelve-again = You can start it again. It goes on where it stopped.
srv-was-folder = It was in this folder
srv-folder-of = folder { $n } of { $total }
shelve-sure = I understand that my mail moves on the server

# Accounts
general = General
sending = Sending
look = Look
reading = Reading
quick = Quick groups in lists
quick-about = The icons of your protected groups replace "Change group" in the rows. A right click still has all groups.
ask-spam = Ask before "Spam always, whole sender"
ask-spam-about = Off: one click moves all mail of the sender to spam, also from other groups. Protected mail stays.
keyboard = Keyboard
servers = Server settings
servers-auto = Found automatically
not-checked = Not checked yet
account-unread = { NUM($n) } unread
name-about = Only you see it, here in Sheaf
account-remove = Remove account
account-remove-title = Remove from this computer
account-remove-about = The rules, undo log and password go too. Mail stays on the server
folder-auto = Automatic
folder-archive-about = Archived mail goes here
folder-spam-about = Sheaf shows mail of these folders in Spam
folder-rules-on = { NUM($n) } of { NUM($total) }
done-locked = { NUM($n) } stay, because they look protected
locked = Rules do not move { NUM($n) } of these mails. They look like: { $kinds }
rule-auto = Fill this group automatically
rule-auto-about = Mail that looks like this goes to the group. If off, it stays in the other groups, and rules still do not move it.
rule-auto-on = automatic
srv-spam-folder = This mail is in a spam folder
arrived = { NUM($n) } new since your last visit
recent-above = Above are recent mails

# Groups become folders
shelve-move = The mail of each group moves to its folder on the mail server. You see this in all your mail programs.
shelve-new = New mail still comes to the inbox. Start this again when you want to move it too.
shelve-undo = No mail is deleted. The undo log can move the mail back.
shelve-name = Folder for { $name }
shelve-tidy = Delete old folders. Their mail goes to the inbox first
shelve-none = No protected group has mail
shelve-done = Done. Mails moved: { NUM($n) }. Old folders deleted: { NUM($folders) }.
shelve-filters = Check the filters at your mail provider. A filter that uses a deleted folder can stop working.

# Clean the undo log
log-size = Size on this computer: { $size }
log-clean = Clean the log
log-older = Older than { NUM($n) } days
log-all = Everything
log-count = Entries: { NUM($entries) }, mails: { NUM($n) }
log-clean-note = You cannot undo these moves here after this. Your mail stays where it is, and your rules keep working.
log-clean-do = Clean
log-cleaned = Entries removed: { NUM($n) }
srv-log-days = the number of days is wrong

# Close a mail that is not sent
leave-draft = Save this mail as a draft?
leave-changes = Save the changes to this draft?
leave-where = It goes to the drafts of { $account }.
leave-gone = If you do not save it, the text is gone.
leave-old = If you do not save them, the last saved version stays.
leave-save = Save draft
leave-drop = Do not save
leave-stay = Keep writing
discard-trash = The saved draft goes to the trash.

# Folders in the menu
tree-about = The folders of your mail provider. You can only read them here.
menu-lines = Lines in the menu
spam-ours = Sent here by you or your rules ({ NUM($n) })
spam-ours-about = Also show the spam that you or a "Spam always" rule moved here
spam-our = Yours
via-hidden = { $addr }, via Hide My Email
real-sender = Real sender
help-onet = From 13 January 2027, Onet needs an app password (an extra password for this app). How to create one:
help-interia = Switch on IMAP in the mail settings first. Two-step login must be off, because Interia then refuses all mail programs:
help-second = Use your normal mail password. With two-step login, create an app password (an extra password for this app) in your account settings.
no-tuta = Tuta does not work with other mail programs.
no-proton = Proton works with other mail programs only through its paid Bridge. Sheaf does not support that yet.
updates = Updates
update-auto = Update automatically
update-about = Sheaf looks for a new version once a day. With this on, it also downloads it. Then it asks you to restart. With this off, a button at the top right tells you.
update-by-hand = This Sheaf cannot replace its own file. A button at the top right opens the download page when there is a new version.
update-now = You have version { $version }.
update-new = Download Sheaf { $version }
update-page = Sheaf { $version } is here. Open the download page
update-loading = Downloading Sheaf { $version }
update-ready = Sheaf { $version } is ready. Restart to use it
update-wait = Sheaf restarts when you close the mail. Click the button again to stop this
update-stopped = No restart now
update-restart = Restarting Sheaf…
restart = Restart
srv-update-get = Cannot download the new version. Try again later
srv-update-restart = Cannot start the new version. Sheaf stays as it is
safety = Safety
sites = Warn about dangerous websites
sites-about = Checks the links of a mail when you open it. The lists come from CERT Polska, the 165 anti-fraud line of the police in Taiwan, and the PhishDestroy community. Sheaf downloads the full lists. No link and no mail data leaves this computer.
sites-wait = Downloading the lists…
sites-now = { NUM($n) } websites, updated { $when }.
sites-old = The last download failed. Sheaf tries again at the next scan.
site-bad = Dangerous website: { $list }. It is on an official warning list ({ $by }). Do not pay and do not enter a password. Links and files of this mail are off.
site-odd = Be careful: { $list } is on a community list of phishing websites ({ $by }). Such a list is sometimes wrong. Check the address before you pay or enter a password.
same = Same folders at your providers
same-start = Set up
same-about = Gives all your accounts the same folders as your groups in Sheaf. Old folders go away, and their mail goes to the inbox. If your provider does not let a folder go, it stays there empty. You see all steps before anything moves.
shelve-gmail = In Gmail, folders are labels. The mail gets the label and leaves the inbox.
shelve-old = Sheaf tries to delete: { $list }. If the provider does not let a folder go, it stays there empty.
shelve-kept = Your provider does not let these folders go, so they stay empty: { $list }.
srv-folder-own = the mail server does not let this folder go
shelve-same = Everything is already in place. All mail of your groups is in the folder of its group.
folder-stuck = Kept by your provider, Sheaf ignores them: { $list }
same-file = Keep these folders up to date
same-file-about = At each scan, Sheaf moves new mail of your groups to the folders of these groups. It also empties the folders that your provider keeps: other mail there goes to the inbox. The undo log has each move.
shelve-ready = Done
shelve-in = In every account: { $list }
same-file-first = Use "Set up" first. Then Sheaf can move new mail to these folders at each scan.
shelve-own = Mail that you wrote
find-go = Go to
find-similar = Similar
find-all-similar = All similar mails
find-recent = Last searches
find-forget = Clear
find-choose = choose
find-open = open
search-near = No sender or title has "{ $q }". These are similar.
find-inside = Search the text of the mails too
search-inside = Searching the text…
hit-text = in the text
hit-head = in the headers
scan-start = Connecting…
find-remove = Remove "{ $q }"

## Empty pages
no-answer = { $n ->
    [one] Could not check { $name }
   *[other] Could not check { NUM($n) } accounts
}
try-again = Try again
blank-all = Show all accounts
blank-inbox = Inbox zero. Well done
blank-inbox-name = Inbox zero. Well done, { $name }
blank-inbox-about = You took care of every mail. Go and do something nice.
blank-unread = You have read everything
blank-unread-about = New mail shows here when it comes.
blank-starred = No stars left
blank-starred-about = Nothing waits for a second look.
blank-g1 = Nothing looks suspicious
blank-g1-about = Sheaf checks each new mail for fake senders and puts them here.
blank-g2 = Nothing is protected yet
blank-g2-about = Choose "Change group" on a mail that matters. It then stays safe from your rules.
blank-kind = { $name } is empty for now
blank-kind-about = Choose "Change group" on a mail that belongs here. New mail from the same sender follows it.
blank-g3 = No patterns right now
blank-g3-about = When mails look alike, Sheaf puts them together here, so you handle them with one click.
blank-g4 = Nothing is mixed
blank-g4-about = Senders with many different mails show here.
blank-g5 = No single mails
blank-g5-about = A sender with only one mail shows here.
blank-g6 = Nobody waits for you
blank-g6-about = Mail from real people shows here.
blank-g7 = No spam. Lucky you
blank-g7-about = Spam from your mail providers and from your rules shows here.
blank-done = This group is done
blank-done-about = No mail is left in it.
blank-sent = You have not sent mail yet
blank-sent-about = Mail that you send shows here.
blank-drafts = No drafts
blank-drafts-about = A mail that you start and save waits here.
blank-archive = The archive is empty
blank-archive-about = Archived mail stays here, out of your way.
blank-trash = The trash is empty
blank-trash-about = Deleted mail waits here until your mail provider removes it.
blank-folder = This folder is empty
blank-folder-about = Your mail provider has no mail in it.
blank-unsub = No newsletters to leave
blank-unsub-about = Senders with an unsubscribe link show here.
blank-looking = Still looking for "{ $q }"
blank-looking-about = No sender or title has it. Your mail servers search the text now.
blank-search = Nothing found for "{ $q }"
blank-search-about = Try another word, or only a part of it. This search does not include spam.
blank-search-spam = No spam with "{ $q }"
blank-search-spam-about = Try another word, or only a part of it.
blank-in-spam = Search in spam
blank-rules-about = Choose "always" on a group, and Sheaf remembers it as a rule.
blank-log-about = Every move that Sheaf makes shows here, so you can take it back.
blank-read = This mail did not open
mail-client = mail client
saved-file = Saved in your downloads folder: { $name }
window = Window
window-start = Start with the computer
window-start-about = Sheaf starts in the background when you sign in.
window-keep = Keep running when you close the window
window-keep-about = Sheaf goes on checking your mail. Open it again from the app menu.
srv-open-link = Cannot open this link
srv-save-file = Cannot save the file
tab-transfer = Transfer
export = Export
export-do = Export
export-about = A .sheaf file with your settings, groups and rules. It has the addresses in your rules, but no mail, accounts or passwords.
import = Import
import-do = Choose a file
import-about = Adds a .sheaf file to what you have. You see the changes first.
import-part-settings = Settings
import-part-groups = Protected groups and their words
import-part-rules = Rules
import-settings = Settings that change: { NUM($n) }
import-groups = New groups: { $list }
import-changed = Groups that change: { NUM($n) }
import-rules = New rules: { NUM($n) }
import-other = Rules that get another action: { NUM($n) }
import-spam = Of these, rules for spam: { NUM($n) }
import-skipped = Rules that do not fit here, so Sheaf leaves them out: { NUM($n) }
import-same = Nothing new. You already have all of this.
import-safe = Sheaf will never warn you about these senders: { $list }. Import this only if you trust the file.
import-next = The rules work from the next scan. The undo log can move mail back.
import-go = Import
import-done = Imported
srv-not-sheaf = This is not a Sheaf file
srv-new-sheaf = This file needs a newer version of Sheaf
