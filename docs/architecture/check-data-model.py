"""Executable ADR-001 design examples. No network, dependencies or persistent files."""
import sqlite3

SCHEMA = """
CREATE TABLE account(id INTEGER PRIMARY KEY, balance INTEGER NOT NULL CHECK(balance>=0),
                     cursor INTEGER NOT NULL);
CREATE TABLE result(account INTEGER NOT NULL REFERENCES account(id), cmd TEXT NOT NULL,
                    payload TEXT NOT NULL, answer INTEGER NOT NULL, PRIMARY KEY(account,cmd));
CREATE TABLE ledger(account INTEGER NOT NULL, cmd TEXT NOT NULL, line INTEGER NOT NULL,
                    delta INTEGER NOT NULL, PRIMARY KEY(account,cmd,line),
                    FOREIGN KEY(account,cmd) REFERENCES result(account,cmd));
INSERT INTO account VALUES(1,0,0);
"""


def database():
    db = sqlite3.connect(":memory:")
    db.execute("PRAGMA foreign_keys=ON")
    return db


def change(db, key, payload, delta_for, now=None, abort=False):
    """Integer fixture for one account; production locks are specified in the ADR."""
    with db:
        db.execute("BEGIN")
        cached = db.execute("SELECT payload,answer FROM result WHERE account=1 AND cmd=?",
                            (key,)).fetchone()
        if cached is not None:
            if cached[0] != payload:
                raise ValueError("IDEMPOTENCY_CONFLICT")
            return cached[1]
        balance, cursor = db.execute("SELECT balance,cursor FROM account WHERE id=1").fetchone()
        delta = delta_for(cursor)
        if balance + delta < 0:
            raise ValueError("INSUFFICIENT_FUNDS")
        answer = balance + delta
        db.execute("INSERT INTO result VALUES(1,?,?,?)", (key,payload,answer))
        if delta:
            db.execute("INSERT INTO ledger VALUES(1,?,1,?)", (key,delta))
        db.execute("UPDATE account SET balance=?,cursor=? WHERE id=1",
                   (answer,cursor if now is None else max(cursor,now)))
        if abort:
            raise RuntimeError("injected before commit")
        return answer


def idle(db, key, now_minutes):
    # 1 unit/minute, cap = 120 minutes, no fractional remainder at this rate.
    return change(db,key,"claim",lambda cursor:min(120,max(0,now_minutes-cursor)),now_minutes)


def expect_error(exception, code, fn):
    try:
        fn()
    except exception as exc:
        assert str(exc) == code
    else:
        raise AssertionError(f"Expected {code}")


def main():
    db = database()
    db.executescript(SCHEMA)
    credit = lambda: change(db,"A","credit:50",lambda _:50)
    expect_error(RuntimeError,"injected before commit",
                 lambda:change(db,"A","credit:50",lambda _:50,abort=True))
    assert db.execute("SELECT COUNT(*) FROM ledger").fetchone() == (0,)
    assert db.execute("SELECT COUNT(*) FROM result").fetchone() == (0,)
    assert db.execute("SELECT balance FROM account").fetchone() == (0,)
    assert credit() == 50

    # Restart application from a durable-state snapshot, with no cache state.
    restored = database()
    db.backup(restored)
    db.close()
    db = restored
    assert credit() == 50
    assert db.execute("SELECT COUNT(*) FROM ledger").fetchone() == (1,)
    expect_error(ValueError,"IDEMPOTENCY_CONFLICT",
                 lambda:change(db,"A","credit:500",lambda _:500))
    assert change(db,"B","spend:40",lambda _:-40) == 10
    expect_error(ValueError,"INSUFFICIENT_FUNDS",
                 lambda:change(db,"C","spend:40",lambda _:-40))
    assert credit() == 50  # Original result, not a balance read.
    assert db.execute("SELECT balance FROM account").fetchone() == (10,)

    assert idle(db,"D",240) == 130
    assert idle(db,"E",240) == 130
    assert idle(db,"F",239) == 130
    assert db.execute("SELECT cursor FROM account").fetchone() == (240,)
    assert idle(db,"G",245) == 135
    assert db.execute("SELECT SUM(delta),COUNT(*) FROM ledger").fetchone() == (135,4)
    assert db.execute("PRAGMA foreign_key_check").fetchall() == []
    db.close()
    print("PASS: rollback, replay after restore, payload conflict, spend bounds, AFK cap/cursor, reconciliation")


if __name__ == "__main__":
    main()
