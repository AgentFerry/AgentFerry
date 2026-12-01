import { readFile, stat } from "node:fs/promises";
import { createRequire } from "node:module";

export type SqlValue = string | number | bigint | null | Uint8Array;

export interface SqliteReader {
  all<T = Record<string, unknown>>(sql: string, params?: SqlValue[]): Promise<T[]>;
  close(): void;
  /** "node:sqlite" handles WAL; "sql.js" only sees the main file. */
  backend: "node:sqlite" | "sql.js";
}

const MAX_DB_BYTES = 512 * 1024 * 1024;

function plain<T>(row: Record<string, unknown>): T {
  return Object.assign({}, row) as T;
}

async function openNodeSqlite(file: string): Promise<SqliteReader | null> {
  try {
    const mod = (await import("node:sqlite")) as unknown as {
      DatabaseSync: new (
        path: string,
        opts?: { readOnly?: boolean },
      ) => {
        prepare(sql: string): { all(...params: SqlValue[]): Record<string, unknown>[] };
        close(): void;
      };
    };
    const db = new mod.DatabaseSync(file, { readOnly: true });
    return {
      backend: "node:sqlite",
      async all<T>(sql: string, params: SqlValue[] = []) {
        return db.prepare(sql).all(...params).map((r) => plain<T>(r));
      },
      close() {
        try {
          db.close();
        } catch {
          /* already closed */
        }
      },
    };
  } catch {
    return null;
  }
}

async function openSqlJs(file: string): Promise<SqliteReader | null> {
  try {
    const st = await stat(file);
    if (st.size > MAX_DB_BYTES) return null;
    const initSqlJs = (await import("sql.js")).default;
    const require = createRequire(import.meta.url);
    const wasm = require.resolve("sql.js/dist/sql-wasm.wasm");
    const SQL = await initSqlJs({ locateFile: () => wasm });
    const bytes = await readFile(file);
    const db = new SQL.Database(bytes);
    return {
      backend: "sql.js",
      async all<T>(sql: string, params: SqlValue[] = []) {
        const stmt = db.prepare(sql);
        try {
          if (params.length) stmt.bind(params);
          const rows: T[] = [];
          while (stmt.step()) rows.push(plain<T>(stmt.getAsObject()));
          return rows;
        } finally {
          stmt.free();
        }
      },
      close() {
        try {
          db.close();
        } catch {
          /* ignore */
        }
      },
    };
  } catch {
    return null;
  }
}

/**
 * Opens SQLite stores read-only. node:sqlite is preferred because it applies
 * the WAL; sql.js is the portable fallback for runtimes without node:sqlite.
 */
export async function openSqlite(file: string): Promise<SqliteReader | null> {
  return (await openNodeSqlite(file)) ?? (await openSqlJs(file));
}

export function blobToBytes(value: unknown): Uint8Array | null {
  if (value instanceof Uint8Array) return value;
  if (value instanceof ArrayBuffer) return new Uint8Array(value);
  if (typeof value === "string") {
    try {
      return new Uint8Array(Buffer.from(value, "binary"));
    } catch {
      return null;
    }
  }
  return null;
}
