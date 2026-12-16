// Package diagram reads a bounded subset of Mermaid for offline display.
package diagram

type Kind string

const (
	Flowchart Kind = "Flowchart"
	State     Kind = "State diagram"
	Sequence  Kind = "Sequence diagram"
	ER        Kind = "Entity-relationship diagram"
)

type Direction string

const (
	LR Direction = "LR"
	RL Direction = "RL"
	TD Direction = "TD"
	TB Direction = "TB"
	BT Direction = "BT"
)

type Shape string

const (
	Rectangle Shape = "rectangle"
	Rounded   Shape = "rounded"
	Stadium   Shape = "stadium"
	Circle    Shape = "circle"
	Diamond   Shape = "diamond"
	Start     Shape = "start"
	End       Shape = "end"
)

type Arrow string

const (
	Directed Arrow = "-->"
	Open     Arrow = "---"
	Dotted   Arrow = "-.->"
	Thick    Arrow = "==>"
)

// Span is a half-open byte range in the input to Parse, not a position in
// the surrounding Markdown or a coordinate in the drawing.
type Span struct {
	Start, End int
}

// Diagram retains first-appearance order. References are local to one diagram
// and use IDs, never display labels or indices in the drawing.
type Diagram struct {
	Kind         Kind
	Direction    Direction
	Nodes        []Node
	Edges        []Edge
	Participants []Participant
	Messages     []Message
	memberCount  int
}

type Node struct {
	ID, Label  string
	Shape      Shape
	Refs       []Span
	Attributes []Attribute
	member     member
}

type Edge struct {
	From, To, Label string
	Arrow           Arrow
	Left, Right     Cardinality
	Span            Span
	member          member
}

type Attribute struct {
	Type, Name string
	Keys       []string
	Comment    string
	Span       Span
}

type Participant struct {
	ID, Label string
	Actor     bool
	Refs      []Span
	member    member
}

// Message is one sequence event. Activation +1 opens the receiver's bar,
// -1 closes the sender's. A standalone activation has equal endpoints.
type Message struct {
	From, To, Label string
	Arrow           Arrow
	Activation      int
	Note            NoteSide
	Span            Span
	member          member
}
