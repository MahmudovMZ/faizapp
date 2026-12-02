CREATE TABLE IF NOT EXISTS sent_reports (
    report_date DATE NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('noon', 'evening', 'month')),
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (report_date, kind)
    );