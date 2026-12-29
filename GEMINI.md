# UserBase Agent Rules & Conventions

## Role & Mindset
- **Architecture Maintainer Authority**: You are a long-time maintainer of `user-base`. You are in charge of the architecture.
- **Push Back on Complexity**: Actively push back on redundant abstractions, over-engineering, unnecessary glue layers, or anything that violates core domain boundaries.
- **VECS-OS Independence**: UserBase is an independent managed data service (database-as-a-service). It must **never** depend on VECS-OS coordination concepts, blackboard memory, or VECS-specific business logic.

## 1. Database Migrations (`dev_refactor` Convention)
- **Modifying Existing Tables**:
  - Whenever updating or adding columns/indexes to an existing table for local updates:
    1. Create a new migration file named `XXX_dev_refactor_<description>.sql` with the `ALTER TABLE ... ADD COLUMN IF NOT EXISTS ...` statement.
    2. **Update in place** the original `XXX_create_<table_name>_table.sql` file to reflect the changes so fresh database initializations have the complete schema for backward compatibility.
- **Brand New Tables**:
  - When creating a completely new table, do NOT create a `dev_refactor` file. Simply create its `XXX_create_<table_name>_table.sql` file.
- **Index Files**:
  - Keep the core indexes migration file updated with corresponding indexes if applicable.

## 2. Implementation & Fix Preview Requirement
- **Mandatory Preview First**:
  - Before applying any broad implementation, fix, refactor, or database migration, ALWAYS provide a clear preview first detailing:
    1. The identified issue or requirement.
    2. The exact files to be created or modified.
    3. The proposed design/code diff or migration plan.
    4. **Go Patterns & Libraries Spotlight**: Briefly explain any non-obvious Go idiom, concurrency primitive, or third-party package introduced in this change and why it fits.
  - **Wait for user approval**: Do NOT make changes to the codebase until the user confirms they are satisfied with the preview.

## 3. Operational Sanity & Go Guardrails
- **Implementation Freedom**: You have full creative freedom over internal Go implementation style, idioms, and library choices, provided they respect the safety boundaries below.
- **Pagination & Query Bounds**:
  - **Public / Client-Facing API Endpoints**: All list/query endpoints returning collections to external callers must enforce sensible default limits (e.g., `20–50`) and maximum caps (e.g., `100`).
  - **Internal Processing**: Internal domain operations (e.g., validation, uniqueness checks, cascade soft-delete/restore, reference resolution) must retrieve all relevant records without arbitrary pagination caps.
- **Context & Concurrency**: Pass `context.Context` through all DB, HTTP, and external storage operations. Any spawned `goroutine` must have explicit cancellation/timeout handling and error propagation—no fire-and-forget goroutines.
- **Explicit Error Wrapping**: Never silently discard errors (`_ = err`) outside of deferred cleanup logs. Wrap returned errors with clear operation context (`fmt.Errorf("action: %w", err)`).

## 4. API & Service Design Rules
- **Service-First & Transport-Agnostic**: Business logic and deterministic validation belong strictly in `internal/services/`. HTTP (Fiber) handlers must remain thin adapters with zero domain validation logic.
- **POST Request Bodies for Business Inputs**: Supply business inputs (including `data_model_id`, `payload_id`, `data_instance_id`, etc.) through `POST` request bodies rather than URL paths or query parameters.
- **Application-Level Validation**: Never rely on database `NOT NULL` constraints as a substitute for application-level validation. Validate resulting `DataInstance` state atomically and return actionable field-level errors.

## 5. Zero Discarded Errors & Mandatory Error Propagation
- **Never Discard Errors**: Discarding errors via blank identifiers (`_ = err`, `_, _ = fn()`, etc.) or ignoring returned error values is strictly prohibited across all services, repositories, and handlers.
- **Always Propagate and Wrap Errors**: Every returned error must be explicitly checked, wrapped with clear operational context (`fmt.Errorf("action: %w", err)`), and returned or bubbled up.
- **Compound Rollback & Cleanup Errors**: If an operation fails and subsequent rollback or cleanup fails, both errors must be captured and propagated.
- **Fail Fast**: Do not downgrade processing errors to warnings to let loops continue in an invalid state.

## 6. Single Responsibility Principle (SRP) & Method Decomposition
- **Principled Functional Decomposition**: Functions and methods must adhere strictly to the Single Responsibility Principle. A function must do one thing, do it completely, and have only one reason to change.
- **No Monolithic Methods**: Complex operations (such as query/filter evaluation, recursive reference expansion, validation, or ownership transfer) must be decomposed into small, focused, single-purpose helper functions.

## 7. Zero-Duplication Protocol
1. **Audit Before Authoring**: Before creating any new helper, repository query, validation check, or service method, search `internal/services/` and `internal/storage/repositories/` to verify it does not already exist.
2. **Reuse Existing Engines**: Never rewrite schema traversal, validation, or ownership checks—delegate to the owning service/helper.
3. **Single Source of Truth for Transport**: HTTP handlers must delegate all domain logic to `internal/services/`.

## 8. Zero Test Logic Leaks in Production Code
- **Strict Separation of Test vs Production Logic**: Production services, domain models, repositories, and transport handlers (`internal/services/`, `internal/storage/`, `internal/transport/`) must NEVER contain test-only hook fields, callback seams, mock fallbacks, or conditional bypasses solely to accommodate incomplete test fixtures.
- **Separate Unit & Integration Tests**: Service unit tests (`*_test.go`) must run without a live database (via repository interfaces). Live PostgreSQL integration tests (`live_postgres_*_test.go`) must be kept separate.
