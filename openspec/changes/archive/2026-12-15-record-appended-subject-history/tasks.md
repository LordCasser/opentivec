## 1. Reproduce the missing history

- [x] 1.1 Exercise a device ban followed by a subject extension through both store APIs. Confirm the original stores lose the history after the active ban expires.

## 2. Record new subjects

- [x] 2.1 Update both stores and verify the history window, owner isolation, repeated extensions, escalation, grace and lift behavior.
- [x] 2.2 Verify Redis conflicts during extension, inheritance, refresh and lift under both key layouts, including a late grace key.
- [x] 2.3 Run vet and race tests in both Go modules and validate the OpenSpec change in strict mode.
