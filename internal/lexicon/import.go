package lexicon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type ImportLine struct {
	Line   int
	Text   string
	Reason string
}

type ImportResult struct {
	New       []ImportLine
	Skipped   []ImportLine
	Conflicts []ImportLine
	Invalid   []ImportLine
	Imported  int
}

func (r ImportResult) CanImport() bool {
	return len(r.New) > 0 && len(r.Conflicts) == 0 && len(r.Invalid) == 0
}

func (s *Store) importPlan(text string) ImportResult {
	result := ImportResult{}
	type occupiedWord struct {
		canonical bool
		owner     string
	}
	occupied := map[string]occupiedWord{}
	for _, term := range s.terms {
		occupied[spellingKey(term.Text)] = occupiedWord{canonical: true, owner: term.Text}
		for _, alias := range term.Aliases {
			occupied[spellingKey(alias)] = occupiedWord{owner: term.Text}
		}
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	seen := map[string]bool{}
	for index, raw := range strings.Split(text, "\n") {
		word := strings.TrimSpace(raw)
		if word == "" {
			continue
		}
		line := ImportLine{Line: index + 1, Text: word}
		if !utf8.ValidString(word) || utf8.RuneCountInString(word) > 256 || strings.IndexFunc(word, unicode.IsControl) >= 0 {
			line.Reason = "不能超过 256 字或包含控制字符"
			result.Invalid = append(result.Invalid, line)
			continue
		}
		key := spellingKey(word)
		if seen[key] {
			line.Reason = "本批次重复（不区分大小写）"
			result.Skipped = append(result.Skipped, line)
			continue
		}
		seen[key] = true
		if existing, ok := occupied[key]; ok {
			if existing.canonical {
				line.Reason = "词条已存在，保留原配置"
				result.Skipped = append(result.Skipped, line)
			} else {
				line.Reason = fmt.Sprintf("已作为「%s」的别名使用", existing.owner)
				result.Conflicts = append(result.Conflicts, line)
			}
			continue
		}
		result.New = append(result.New, line)
	}
	return result
}

func (s *Store) PreviewImport(ctx context.Context, text string) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ImportResult{}, sql.ErrConnDone
	}
	if err := ctx.Err(); err != nil {
		return ImportResult{}, err
	}
	return s.importPlan(text), nil
}

func (s *Store) Import(ctx context.Context, text string) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ImportResult{}, sql.ErrConnDone
	}
	if err := ctx.Err(); err != nil {
		return ImportResult{}, err
	}
	result := s.importPlan(text)
	if len(result.Conflicts) != 0 || len(result.Invalid) != 0 {
		return result, errors.New("包含别名冲突或无效行，未导入任何词条，请修正文本文字")
	}
	if len(result.New) == 0 {
		return result, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	for _, line := range result.New {
		inserted, err := tx.ExecContext(ctx, `INSERT INTO terms(text,enabled,mode) VALUES(?,1,'auto')`, line.Text)
		if err != nil {
			return result, err
		}
		id, err := inserted.LastInsertId()
		if err != nil {
			return result, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO spellings(term_id,position,word,spelling_key) VALUES(?,0,?,?)`, id, line.Text, spellingKey(line.Text)); err != nil {
			return result, err
		}
	}
	st, err := readState(ctx, tx)
	if err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	s.publish(st)
	result.Imported = len(result.New)
	return result, nil
}
