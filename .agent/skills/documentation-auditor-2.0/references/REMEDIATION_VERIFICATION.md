# Remediation Verification Protocol

Use only after the user explicitly authorizes changes and the remediation has been applied.

## Verification steps

1. Compare actual changed paths with the approved remediation plan.
2. Verify each change against its finding ID and acceptance criterion.
3. Recheck affected inbound/outbound links, anchors, navigation, includes, and literal path references.
4. Revalidate corrected claims against the same authoritative evidence used in the audit, or explain why the evidence changed.
5. Confirm canonical-source links and archive notices.
6. Check that no unique historical evidence or meaning was unintentionally lost.
7. Run relevant format/build/link validators when available; do not claim a validator ran unless it did.
8. Recalculate affected metrics using the same definitions and comparable scope.
9. Record residual risk, owner decisions, and any failed checks.

## Result states

`VERIFIED`, `VERIFIED_WITH_LIMITATIONS`, `NOT_VERIFIED`, `REGRESSION_FOUND`.

Do not mark a finding fixed merely because a file was edited. A change is verified only when its acceptance criterion passes.
