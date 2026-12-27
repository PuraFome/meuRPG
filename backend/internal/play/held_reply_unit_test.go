package play

import (
	"reflect"
	"testing"

	"connectrpc.com/connect"
)

// replyCase is one answer to one question of a held roll: msg is the refusal, empty when the answer passes as state.
type replyCase struct {
	name  string
	h     heldRoll
	key   string
	state answerState
	msg   string
	want  heldReply
}

func replyCases(q questionKind, asked heldRoll, notAsked string) []replyCase {
	resolved := asked
	resolved.AnswerKey = new("end")
	same := heldReply{holdID: "h", key: "end", question: q}
	return []replyCase{
		{name: "not asked", h: heldRoll{ID: "h"}, key: "k", msg: notAsked},
		{name: "asked and open", h: asked, key: "k", state: answerOpen, want: heldReply{holdID: "h", key: "k", question: q}},
		{name: "resolved, another key", h: resolved, key: "k", msg: "the roll was answered already"},
		{name: "resolved, the same key", h: resolved, key: "end", state: answerSettled, want: same},
	}
}

func wantReply(t *testing.T, q questionKind, c replyCase) {
	t.Helper()
	got, state, err := c.h.replyTo(answerRequest{key: c.key, question: q})
	if c.msg != "" {
		wantPlainRefusal(t, c.name, err, connect.CodeFailedPrecondition, c.msg)
		return
	}
	if err != nil || state != c.state || !reflect.DeepEqual(got, c.want) {
		t.Errorf("%s: replyTo() = %+v, %v, %v; want %+v, %v", c.name, got, state, err, c.want, c.state)
	}
}

func TestTheAnswerToIndomitableAndStrokeOfLuckAsTheRollStands(t *testing.T) {
	t.Parallel()
	for q, c := range map[questionKind]struct {
		asked    heldRoll
		notAsked string
	}{
		askIndomitable: {heldRoll{ID: "h", IndomAsk: true}, "the roll asks no Indomitable question"},
		askStroke:      {heldRoll{ID: "h", StrokeAsk: true}, "the roll asks no Stroke of Luck question"},
	} {
		for _, rc := range replyCases(q, c.asked, c.notAsked) {
			wantReply(t, q, rc)
		}
	}
}

// laterCases are the answers to a question answered before the roll was: held for the next question, or resolved by it.
// Its own key is "own", the key the roll was resolved with is "end". repeated is what the same answer again replies.
func laterCases(held heldRoll, answered string, repeated heldReply) []replyCase {
	resolved := held
	resolved.AnswerKey = new("end")
	return []replyCase{
		{name: "held, the same key", h: held, key: "own", state: answerRepeated, want: repeated},
		{name: "held, another key", h: held, key: "k", msg: answered},
		{name: "resolved, its own key", h: resolved, key: "own", state: answerSettled, want: heldReply{holdID: "h", key: "end", question: askDie}},
		{name: "resolved, the last key", h: resolved, key: "end", state: answerSettled, want: heldReply{holdID: "h", key: "end", question: askDie}},
	}
}

func TestTheAnswerToLuckyAsTheRollStands(t *testing.T) {
	t.Parallel()
	asked := heldRoll{ID: "h", LuckyIndex: new(int32(0))}
	held := asked
	held.LuckyAnswerKey, held.LuckyTo = new("own"), new(int32(8))
	repeated := heldReply{holdID: "h", key: "own", question: askLucky, reroll: &luckyReroll{Index: 0, From: 1, To: 8}}
	cases := laterCases(held, "the Lucky question was answered already", repeated)
	cases = append(cases, replyCases(askLucky, asked, "the roll asks no Lucky question")[:3]...)
	for _, c := range cases {
		wantReply(t, askLucky, c)
	}
}

func TestTheAnswerToARerollAsTheRollStands(t *testing.T) {
	t.Parallel()
	asked := heldRoll{ID: "h", RerollAsk: true, RerollIndex: new(int32(0))}
	held := asked
	held.RerollAnswerKey, held.RerollFrom, held.RerollTo = new("own"), new(int32(2)), new(int32(8))
	repeated := heldReply{holdID: "h", key: "own", question: askReroll}
	cases := laterCases(held, "the reroll question was answered already", repeated)
	cases = append(cases, replyCases(askReroll, asked, "the roll asks no reroll question")[:3]...)
	for _, c := range cases {
		wantReply(t, askReroll, c)
	}
}

// Each of the two last questions reads what was asked and answered of it from its own columns of the row. The
// other question's columns say the opposite, and both answers come before the database.
func TestEachLastQuestionReadsItsOwnColumns(t *testing.T) {
	t.Parallel()
	var ae answering
	for _, c := range []struct {
		name string
		q    func(heldRoll) lastQuestion
		h    heldRoll
		held bool
	}{
		{"Stroke of Luck asked", ae.strokeLast, heldRoll{StrokeAsk: true, IndomAnswerKey: new("other")}, true},
		{"Stroke of Luck answered", ae.strokeLast, heldRoll{StrokeAnswerKey: new("own"), IndomAsk: true}, false},
		{"Indomitable asked", ae.indomitableLast, heldRoll{IndomAsk: true, StrokeAnswerKey: new("other")}, true},
		{"Indomitable answered", ae.indomitableLast, heldRoll{IndomAnswerKey: new("own"), StrokeAsk: true}, false},
	} {
		q := c.q(c.h)
		got, held, err := (&Service{}).gateLastNext(t.Context(), q, ae, c.h, heldReply{question: askDie}, d20Roll{}, nil)
		if err != nil || held != c.held || (got.Held != nil) != c.held || c.held && got.Held.Asks != q.kind {
			t.Errorf("%s: gateLastNext() asks %v, held %v, %v; want held %v", c.name, got.Held != nil, held, err, c.held)
		}
	}
}
