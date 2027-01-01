// Marks the letters that a search found.
import { el } from "./parts.js";

const plain = (letter) =>
  letter
    .normalize("NFD")
    .replace(/\p{Mn}/gu, "")
    .toLowerCase()
    .replaceAll("ł", "l");
export const wordsOf = (query) => plain(query).split(/\s+/).filter(Boolean);
// The text with each found word marked. The search ignores case and accents, so this does too.
export function lit(text, words) {
  if (!text || !words?.length) return text;
  let flat = "";
  const places = [];
  const marked = new Uint8Array(text.length);
  for (let i = 0; i < text.length; i++)
    for (const letter of plain(text[i])) {
      flat += letter;
      places.push(i);
    }
  for (const word of words)
    for (let i = flat.indexOf(word); i >= 0; i = flat.indexOf(word, i + word.length))
      for (let index = i; index < i + word.length; index++) marked[places[index]] = 1;
  const out = [];
  for (let i = 0, next; i < text.length; i = next) {
    for (next = i + 1; next < text.length && marked[next] === marked[i]; next++);
    out.push(marked[i] ? el("mark", {}, text.slice(i, next)) : text.slice(i, next));
  }
  return out;
}
