package store

import (
	"context"
	"fmt"
	"time"
)

// AchievementSignals sind Zusatzdaten für Abzeichen, die nicht in der
// Rangliste stecken: die Uhrzeit jeder Absage (Frühaufsteher) und die Tage,
// an denen ein Mitglied erst ab- und dann doch zugesagt hat (Doch dabei!).
// Beides gibt es erst seit 2026 vollständig: Absage-Zeitstempel seit August,
// die klassifizierten Nachrichten (ml_messages) seit Juli.
type AchievementSignals struct {
	// AbsenceTimes: Zeitpunkt jeder Absage in Ortszeit Europe/Berlin (nur am
	// Donnerstag selbst eingetragene).
	AbsenceTimes map[string][]time.Time
	// ChangedMind: Tage, an denen erst eine Absage und danach eine Zusage
	// kam.
	ChangedMind map[string][]time.Time
}

// LoadAchievementSignals liest beide Signale für die Tage from bis to
// (inklusive). Labels wie im Admin-UI: eine Korrektur von Hand gewinnt, sonst
// das Label dessen, der entschieden hat (Modell oder Gemini).
func LoadAchievementSignals(ctx context.Context, q Queryer, from, to time.Time) (AchievementSignals, error) {
	sig := AchievementSignals{AbsenceTimes: map[string][]time.Time{}, ChangedMind: map[string][]time.Time{}}
	rows, err := q.QueryContext(ctx, `
		SELECT "userId", (created_at AT TIME ZONE 'Europe/Berlin')
		FROM public.stammtisch_abwesenheit
		WHERE created_at IS NOT NULL AND date >= $1::date AND date <= $2::date
		  -- nur Absagen vom Donnerstag selbst – nachträglich Eingetragenes zählt nicht
		  AND (created_at AT TIME ZONE 'Europe/Berlin')::date = date`, from, to)
	if err != nil {
		return sig, fmt.Errorf("absage-zeiten: %w", err)
	}
	for rows.Next() {
		var id string
		var ts time.Time
		if err := rows.Scan(&id, &ts); err != nil {
			rows.Close()
			return sig, fmt.Errorf("absage-zeiten: %w", err)
		}
		sig.AbsenceTimes[id] = append(sig.AbsenceTimes[id], ts)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return sig, fmt.Errorf("absage-zeiten: %w", err)
	}

	rows, err = q.QueryContext(ctx, `
		WITH lab AS (
		  SELECT user_id, (created_at AT TIME ZONE 'Europe/Berlin') AS ts,
		         COALESCE(corrected_label, CASE WHEN entschieden_von = 'modell' THEN model_label ELSE gemini_label END) AS l
		  FROM public.ml_messages
		  WHERE created_at >= $1::date AND created_at < $2::date + 1)
		SELECT DISTINCT a.user_id, a.ts::date
		FROM lab a JOIN lab b ON b.user_id = a.user_id AND b.ts::date = a.ts::date AND b.ts > a.ts
		WHERE a.l = 'false' AND b.l = 'true'`, from, to)
	if err != nil {
		return sig, fmt.Errorf("doch-dabei: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var day time.Time
		if err := rows.Scan(&id, &day); err != nil {
			return sig, fmt.Errorf("doch-dabei: %w", err)
		}
		sig.ChangedMind[id] = append(sig.ChangedMind[id], day)
	}
	return sig, rows.Err()
}
