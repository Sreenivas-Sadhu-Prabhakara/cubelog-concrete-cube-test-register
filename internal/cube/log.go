package cube

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// EntryVersion tags the canonical form an entry is hashed under. A later
// release that adds a field gives new entries a new tag and keeps hashing old
// ones under this one, so an old register does not read as broken.
const EntryVersion = "cubelog-entry-v1"

// Kinds of entry. The register is only ever appended to.
const (
	KindRules         = "rules"          // acceptance figures for one standard, confirmed or not
	KindSet           = "set"            // a cube set is registered
	KindResult        = "result"         // crushing loads at one test age
	KindCorrectSet    = "correct-set"    // a set's details were wrong; the original stays
	KindCorrectResult = "correct-result" // a result was wrong; the original stays
	KindVoid          = "void"           // a set was registered in error; it stays, marked
)

// Set is one sample of concrete: the cubes (or cylinders) cast from it.
type Set struct {
	ID       string   `json:"id"`
	Batch    string   `json:"batch"`
	Location string   `json:"location"`
	Standard Standard `json:"standard"`
	Grade    int64    `json:"grade"` // hundredths of N/mm2
	Mix      string   `json:"mix,omitempty"`
	Cast     Date     `json:"cast"`
	Shape    string   `json:"shape"` // cube or cylinder
	Size     int      `json:"size"`  // cube side or cylinder diameter, mm
	Note     string   `json:"note,omitempty"`
}

// Result is the crushing of a set's specimens at one test age.
type Result struct {
	Set    string  `json:"set"`
	Age    int     `json:"age"` // nominal age: 7 or 28
	Tested Date    `json:"tested"`
	Loads  []int64 `json:"loads"` // newtons, one per specimen
	By     string  `json:"by"`
	Note   string  `json:"note,omitempty"`
}

// Entry is one line of the register.
type Entry struct {
	V          string    `json:"v"`
	Seq        int       `json:"seq"`
	Kind       string    `json:"kind"`
	Recorded   time.Time `json:"recorded"` // the tool's own clock; the user's dates are inside the payload
	Rules      *Rules    `json:"rules,omitempty"`
	Set        *Set      `json:"set,omitempty"`
	Result     *Result   `json:"result,omitempty"`
	VoidSet    string    `json:"voidSet,omitempty"`
	Supersedes int       `json:"supersedes,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Prev       string    `json:"prev"`
	Hash       string    `json:"hash"`
}

// ComputeHash is SHA-256 over the previous hash and the entry's canonical
// JSON with its own hash left empty.
func ComputeHash(e Entry) (string, error) {
	if e.V != EntryVersion {
		return "", fmt.Errorf("entry %d has version %q, which this release cannot verify", e.Seq, e.V)
	}
	e.Hash = ""
	raw, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	sum.Write([]byte(e.Prev))
	sum.Write([]byte{'\n'})
	sum.Write(raw)
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// Break says where the chain stops verifying.
type Break struct {
	Index  int    `json:"index"` // position in the file, from 0
	Seq    int    `json:"seq"`
	Reason string `json:"reason"`
}

// Verify re-walks the chain from the first entry and returns the first place
// it breaks, or nil when every entry hashes to what it says and links to the
// one before it.
func Verify(entries []Entry) *Break {
	prev := ""
	for i, e := range entries {
		if e.Seq != i+1 {
			return &Break{Index: i, Seq: e.Seq, Reason: fmt.Sprintf("the entry at position %d says it is number %d", i+1, e.Seq)}
		}
		if e.Prev != prev {
			return &Break{Index: i, Seq: e.Seq, Reason: "it does not link to the entry before it"}
		}
		h, err := ComputeHash(e)
		if err != nil {
			return &Break{Index: i, Seq: e.Seq, Reason: err.Error()}
		}
		if h != e.Hash {
			return &Break{Index: i, Seq: e.Seq, Reason: "its content no longer matches its hash: it was changed after it was written"}
		}
		prev = e.Hash
	}
	return nil
}
