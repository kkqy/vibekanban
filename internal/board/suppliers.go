package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/kkqy/vibekanban/internal/agent"
)

type SupplierInfo struct {
	agent.Supplier
	MissingKey bool `json:"missingKey"`
}

func scanSupplier(row scanner) (agent.Supplier, error) {
	var raw []byte
	var s agent.Supplier
	if err := row.Scan(&raw); err != nil {
		return s, err
	}
	err := json.Unmarshal(raw, &s)
	return s, err
}

func (b *Board) Suppliers() ([]SupplierInfo, error) {
	return collect(b.db, `SELECT body FROM suppliers ORDER BY json_extract(body,'$.name'),id`, func(row scanner) (SupplierInfo, error) {
		s, err := scanSupplier(row)
		return SupplierInfo{s, s.MissingKey(*b.keys.Load())}, err
	})
}

func connection(q queryer, client, id string) (agent.Connection, error) {
	if id == "" || id == "native" {
		return agent.Connection{}, nil
	}
	s, err := scanSupplier(q.QueryRow("SELECT body FROM suppliers WHERE id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return agent.Connection{}, errors.New("原供应商已移除，请重新选择供应商")
	}
	if err != nil {
		return agent.Connection{}, err
	}
	return s.ForClient(client)
}

// 更改客户端范围前指出仍在使用该接入的配置。历史快照不依赖当前供应商表。
func supplierUsage(tx *sql.Tx, id string, keep map[string]agent.Endpoint) error {
	rows, err := tx.Query(`SELECT provider, '客户端默认供应商' FROM agent_defaults WHERE supplier_id=?
		UNION ALL SELECT json_extract(value_json,'$.provider'), '代理配置「'||name||'」'
		FROM agent_profiles WHERE json_extract(value_json,'$.supplierId')=?`, id, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var client, source string
		if err := rows.Scan(&client, &source); err != nil {
			return err
		}
		if _, ok := keep[client]; !ok {
			return fmt.Errorf("%s 的%s仍在使用此供应商，请先更换", client, source)
		}
	}
	return rows.Err()
}

func (b *Board) SaveSupplier(id string, s agent.Supplier) (SupplierInfo, error) {
	if err := s.Validate(); err != nil {
		return SupplierInfo{}, err
	}
	s.ID = id
	err := b.update(func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM suppliers WHERE json_extract(body,'$.name')=? AND id!=?)`, s.Name, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errors.New("已有同名供应商，请更换名称")
		}
		if id == "" {
			s.ID = uid()
			_, err := tx.Exec("INSERT INTO suppliers(id,body) VALUES(?,?)", s.ID, encode(s))
			return err
		}
		if err := supplierUsage(tx, id, s.Clients); err != nil {
			return err
		}
		return tx.QueryRow("UPDATE suppliers SET body=? WHERE id=? RETURNING id", encode(s), id).Scan(&s.ID)
	})
	return SupplierInfo{s, s.MissingKey(*b.keys.Load())}, err
}

func (b *Board) RemoveSupplier(id string) error {
	return b.update(func(tx *sql.Tx) error {
		if err := supplierUsage(tx, id, nil); err != nil {
			return err
		}
		return tx.QueryRow("DELETE FROM suppliers WHERE id=? RETURNING id", id).Scan(&id)
	})
}

func (b *Board) SetDefaultSupplier(client, id string) error {
	if len(agent.Protocols(client)) == 0 {
		return ErrMissing
	}
	return b.update(func(tx *sql.Tx) error {
		if id == "" || id == "native" {
			_, err := tx.Exec("DELETE FROM agent_defaults WHERE provider=?", client)
			return err
		}
		if _, err := connection(tx, client, id); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO agent_defaults(provider,supplier_id) VALUES(?,?)
			ON CONFLICT(provider) DO UPDATE SET supplier_id=excluded.supplier_id`, client, id)
		return err
	})
}
