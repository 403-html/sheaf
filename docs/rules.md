# Rules and groups

A decision in Sheaf is for a pattern, not for one mail. "Always" on a row makes a rule, and each scan applies it.

## Patterns

Sheaf compares the subjects of one sender and finds the part that stays the same.

```text
acme/shop run passed ci main
acme/shop run passed ci fix/login     ->  acme/shop run passed ci [branch]
acme/shop run passed ci v2
```

A pattern can have a changing part of any length: "how was your order from [text]". Words such as "failed" or "invoice" are never in a changing part, so important mail does not hide in a pattern.

## What a rule can do

| Rule                      | Effect                                           |
| ------------------------- | ------------------------------------------------ |
| Archive always            | Archives the mails of the pattern                |
| Archive after some days   | Archives only older mail                         |
| Spam always               | Moves the mails to the spam folder               |
| Spam always, whole sender | The same, for all mail from an address           |
| Change group              | Puts the pattern in a protected group            |
| Delete always             | Only in the spam folder: moves spam to the trash |

- A rule can wait: "after 30 days" moves only older mail. It works for one pattern, and only for mail in Patterns.
- "Spam always, whole sender" takes all mail from an address, also in People. Mail in Protected, login codes, password mail and starred mail stay. It asks first if that is more than the row shows. Settings, Layout can turn the question off.
- "Spam always" moves the mail of a pattern to the spam folder at each scan. Mail that you bring back with "Not spam" stays.
- "All other mail" is one row for a sender whose subjects are always new, such as a newsletter. Mail with words such as "invoice" or "code" is not in it.
- Rules for the inbox and your own folders only archive. They never delete. You can switch them off per folder in Settings, Accounts.
- Rules shows all your decisions in one list. "Built in" shows what each built-in rule looks for. You can switch it off, add entries or exclude entries. "Return to default" removes your changes. Suspicious and spam can not be switched off.

## Protected groups

- Protected groups start empty. They have only the mail that you put there. Mail that looks like login codes, bank, work, health, school or government mail stays in the other groups with a shield, and rules do not move it. "Fill this group automatically" in Rules, Groups puts such mail in the group.
- An "always" click on a pattern with a shield is your decision: the rule then also moves that mail. Login codes stay.
- Make your own protected groups in Rules, Groups: a name, an icon, and the senders, domains or subject words.
- Drag a group in Rules, Groups to change its place in the menu. Patterns is always first. An empty protected group stays in the menu with 0. Turn it off to hide it.
- Settings, Layout, "Quick groups in lists" shows the icons of your protected groups in place of "Change group".

## People

- People needs a sign of a person: the name fits the address, or the mail is an answer. All other mail goes to the other groups. "Change group" can put a sender in People.

## Clues from your provider

Provider data is a clue, not a verdict.

- The app finds spam folders by their special-use mark or by name. You can change them in Accounts, Folders.
- Spam shows only what still needs your check. A switch above the list also shows the spam that you or your rules moved there.
- Mail through Apple's Hide My Email shows the real sender, if the mail server verified it. Rules and answers use the hidden address.
- Spam from a sender that also writes to your inbox gets the mark "Maybe good", unless the sender looks fake.
- Spam headers, the `$Junk` keyword and subject tags such as `[SPAM]` count only with a second sign.
