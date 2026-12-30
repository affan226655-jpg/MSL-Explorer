// Package scan40 contains only the public projection. No node client or keys.
package scan40

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Block struct {
	Height                                              int64
	Hash, Parent, Proposer, PreviousStateRoot, DataHash string
	Time                                                time.Time
	Bytes, Count                                        int
}
type Tx struct {
	VMHash                                              string `json:",omitempty"`
	GasUsed                                             uint64 `json:",omitempty"`
	Events                                              string `json:",omitempty"`
	Contract                                            string `json:",omitempty"`
	VMFeeWei                                            string `json:",omitempty"`
	Hash, Payment, From, To, Amount, Fee, Nonce, Result string
	Height                                              int64
}
type Address struct {
	Address, Balance string
	Shard            int
}
type Validator struct {
	ID       string
	Proposed int
}
type Asset struct {
	Contract, Standard, Name, Symbol, Owner, Reviewer, Logo, Initial, Cap, Warnings string
	Height                                                                          uint64
	Decimals, Flags                                                                 uint8
	FeeBps                                                                          uint16
}
type Snapshot struct {
	Registry           []Asset           `json:",omitempty"`
	Runtimes           map[string]string `json:",omitempty"`
	Network, Pin, Root string
	Supply             string
	Archive            bool
	Blocks             []Block
	Transactions       []Tx
	Accounts           []Address
	Validators         []Validator
}
type Index struct {
	*Snapshot
	BlocksByID map[string]Block
	ByHash     map[string]Tx
	ByBlock    map[int64][]Tx
	ByAddress  map[string][]Tx
	Account    map[string]Address
	Proposals  map[string]int
}

func hexID(s string) bool {
	_, e := hex.DecodeString(s)
	return len(s) == 64 && e == nil && strings.ToLower(s) == s
}
func Read(path string) (*Index, error) {
	var s Snapshot
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal(b, &s); e != nil {
		return nil, e
	}
	return Build(&s)
}

var Invalid = errors.New("inconsistent explorer projection")

func Build(s *Snapshot) (*Index, error) {
	if !hexID(s.Network) || !hexID(s.Pin) || !hexID(s.Root) || len(s.Blocks) == 0 {
		return nil, Invalid
	}
	i := &Index{s, map[string]Block{}, map[string]Tx{}, map[int64][]Tx{}, map[string][]Tx{}, map[string]Address{}, map[string]int{}}
	prev := ""
	for n, b := range s.Blocks {
		if b.Height != int64(n+1) || !hexID(b.Hash) || b.Parent != prev || i.BlocksByID[b.Hash].Height != 0 {
			return nil, Invalid
		}
		prev = b.Hash
		i.BlocksByID[b.Hash] = b
		i.BlocksByID[strconv.Itoa(n+1)] = b
		i.Proposals[b.Proposer]++
	}
	for _, a := range s.Accounts {
		i.Account[a.Address] = a
	}
	for _, t := range s.Transactions {
		if !hexID(t.Hash) || t.Height < 1 || t.Height > int64(len(s.Blocks)) || i.ByHash[t.Hash].Height != 0 {
			return nil, Invalid
		}
		i.ByHash[t.Hash] = t
		if t.VMHash != "" {
			if !hexID(t.VMHash) || i.ByHash[t.VMHash].Height != 0 {
				return nil, Invalid
			}
			i.ByHash[t.VMHash] = t
		}
		if t.Payment != "" && t.Result == "confirmed" {
			if !hexID(t.Payment) || i.ByHash[t.Payment].Height != 0 {
				return nil, Invalid
			}
			i.ByHash[t.Payment] = t
		}
		i.ByBlock[t.Height] = append(i.ByBlock[t.Height], t)
		if t.From != "" {
			i.ByAddress[t.From] = append(i.ByAddress[t.From], t)
		}
		if t.To != "" && t.From != t.To {
			i.ByAddress[t.To] = append(i.ByAddress[t.To], t)
		}
	}
	for _, b := range s.Blocks {
		if len(i.ByBlock[b.Height]) != b.Count {
			return nil, Invalid
		}
	}
	return i, nil
}
func (s *Snapshot) Tip() Block { return s.Blocks[len(s.Blocks)-1] }
func (s *Snapshot) Extends(old *Snapshot) bool {
	return s.Network == old.Network && s.Pin == old.Pin && s.Archive == old.Archive && len(s.Blocks) >= len(old.Blocks) && s.Blocks[len(old.Blocks)-1].Hash == old.Tip().Hash && (len(s.Blocks) > len(old.Blocks) || s.Root == old.Root)
}
