// The rules in templates/misthrow.html: node --test site/misthrow.test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const page = readFileSync(new URL("templates/misthrow.html", import.meta.url), "utf8");
const source = page.match(/\/\/ rules start\n([\s\S]*)\/\/ rules end/)[1];
const { COLORS, MIXES, numberAt, colorAt, newCard, stateOf, stateIn, points, crosses, isLocked, total, isOver, cross, setClosed, addPenalty, endByOther, isEmpty, isCard } = new Function(
    `${source}; return { COLORS, MIXES, numberAt, colorAt, newCard, stateOf, stateIn, points, crosses, isLocked, total, isOver, cross, setClosed, addPenalty, endByOther, isEmpty, isCard };`)();

const crossing = (color, ...places) => places.reduce((card, place) => cross(card, color, place), newCard());

test("red and yellow count up, green and blue down", () => {
    assert.deepEqual(["red", "yellow", "green", "blue"].map((color) => [numberAt(color, 0), numberAt(color, 10)]), [[2, 12], [2, 12], [12, 2], [12, 2]]);
});

test("on every card, each color has every number once", () => {
    for (const mix of [undefined, ...MIXES]) {
        const numbers = Object.fromEntries(COLORS.map((color) => [color, []]));
        for (const row of COLORS) {
            for (let place = 0; place <= 10; place++) numbers[colorAt(row, place, mix)].push(numberAt(row, place, mix));
            assert.equal(colorAt(row, 10, mix), row, "the lock is the color of the last number");
        }
        for (const color of COLORS) assert.deepEqual(numbers[color].sort((a, b) => a - b), [2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12]);
    }
    assert.deepEqual(COLORS.map((color) => numberAt(color, 10, "numbers")), [11, 10, 3, 4], "as in the rules");
});

test("a card keeps its mix", () => {
    for (const mix of MIXES) {
        const card = cross(newCard(mix), "red", 0);
        assert.ok(card.mix === mix && isEmpty(newCard(mix)) && isCard(JSON.parse(JSON.stringify(card))));
    }
    assert.ok(!("mix" in newCard()) && !("mix" in newCard("")));
    assert.ok(!isCard({ ...newCard(), mix: "other" }));
});

test("only from left to right", () => {
    const card = crossing("red", 3);
    assert.deepEqual([2, 3, 4].map((place) => stateOf(card.rows.red, place)), ["passed", "crossed", "open"]);
    assert.equal(cross(card, "red", 2), card);
    assert.equal(cross(card, "red", 3), card);
});

test("the last number needs five crosses, and locks the row", () => {
    const four = crossing("red", 0, 1, 2, 3);
    assert.equal(stateOf(four.rows.red, 10), "needsMore");
    assert.equal(cross(four, "red", 10), four);
    const locked = cross(cross(four, "red", 4), "red", 10);
    assert.ok(isLocked(locked.rows.red));
    assert.equal(points(locked.rows.red), 28);
});

test("points are those on the card", () => {
    let card = newCard();
    [0, 1, 3, 6, 10, 15, 21, 28, 36, 45, 55].forEach((worth, count) => {
        assert.equal(points(card.rows.blue), worth);
        if (count < 10) card = cross(card, "blue", count);
    });
    card = cross(card, "blue", 10);
    assert.deepEqual([crosses(card.rows.blue), points(card.rows.blue)], [12, 78]);
});

test("a row someone else locked keeps its points", () => {
    const card = setClosed(crossing("red", 0, 1), "red", true);
    assert.equal(points(card.rows.red), 3);
    assert.equal(cross(card, "red", 5), card);
    assert.equal(stateOf(setClosed(card, "red", false).rows.red, 5), "open");
});

test("two locked rows or four penalties end the game", () => {
    let card = setClosed(crossing("red", 0, 1, 2, 3, 4, 10), "red", true);
    assert.ok(!isOver(card), "one row, locked twice");
    card = setClosed(card, "green", true);
    assert.ok(isOver(card));

    card = newCard();
    for (let count = 0; count < 3; count++) card = addPenalty(card);
    assert.ok(!isOver(card));
    card = addPenalty(card);
    assert.ok(isOver(card));
    assert.equal(addPenalty(card), card);
    assert.equal(total(card), -20);
});

test("nothing can be marked once the game is over", () => {
    const card = setClosed(setClosed(crossing("yellow", 0), "red", true), "green", true);
    assert.equal(cross(card, "yellow", 1), card);
    assert.equal(addPenalty(card), card);
    assert.equal(setClosed(card, "blue", true), card);
    assert.deepEqual([stateIn(card, "yellow", 0), stateIn(card, "yellow", 1), stateIn(card, "blue", 10)], ["crossed", "passed", "passed"]);
    const opened = cross(setClosed(card, "green", false), "yellow", 1);
    assert.equal(points(opened.rows.yellow), 3, "unless a row was closed by mistake");
});

test("someone else can end the game", () => {
    const card = endByOther(crossing("red", 0));
    assert.ok(isOver(card) && isCard(JSON.parse(JSON.stringify(card))));
    assert.equal(total(card), 1);
    assert.equal(cross(card, "red", 1), card);
    assert.equal(addPenalty(card), card);
    assert.equal(endByOther(card), card);
});

test("changes leave the card before them alone, for undo", () => {
    const empty = newCard();
    cross(empty, "red", 0);
    addPenalty(empty);
    setClosed(empty, "blue", true);
    assert.ok(isEmpty(empty));
});

test("knows a saved card from something else", () => {
    assert.ok(isCard(JSON.parse(JSON.stringify(crossing("green", 1, 2)))));
    for (const other of [null, 3, {}, { penalties: 0 }, { penalties: 0, rows: { red: {} } }]) assert.ok(!isCard(other));
});
