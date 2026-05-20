DO $$
BEGIN
  IF to_regclass('public.dream_tracker') IS NOT NULL THEN
    CREATE INDEX IF NOT EXISTS idx_dt_user_status_admission
      ON dream_tracker (user_id, status, admission_id, dream_tracker_id);
  END IF;

  IF to_regclass('public.dream_requirement_status') IS NOT NULL THEN
    CREATE INDEX IF NOT EXISTS idx_drs_tracker_status
      ON dream_requirement_status (dream_tracker_id, status);
  END IF;

  IF to_regclass('public.dream_key_milestones') IS NOT NULL THEN
    CREATE INDEX IF NOT EXISTS idx_dkm_tracker_deadline
      ON dream_key_milestones (dream_tracker_id, deadline_date);
  END IF;

  IF to_regclass('public.admission_paths') IS NOT NULL THEN
    CREATE INDEX IF NOT EXISTS idx_ap_admission_deadline
      ON admission_paths (admission_id, deadline);
  END IF;
END $$;
