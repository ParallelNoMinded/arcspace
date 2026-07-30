# API Specification — HR-Tech Module

## Base URL

```
http://localhost:8080/api/v1
```

## Authentication

All endpoints except `/auth/*` require `Authorization: Bearer <jwt>` header.

## Endpoints

### Auth

| Method | Path | Description |
|--------|------|-------------|
| POST | /auth/login | Вход по логину/паролю |
| POST | /auth/refresh | Обновление access-токена |
| POST | /auth/logout | Инвалидация сессии |

### Students (Целевые студенты)

**GET /students** — список целевиков
- Query: `?page=1&limit=20&search=фам&status=active`
- Response: `{ items: Student[], total: number }`

**POST /students** — создание карточки
```json
{
  "lastName": "Иванов",
  "firstName": "Иван",
  "middleName": "Иванович",
  "university": "МГТУ им. Баумана",
  "course": 3,
  "contractNumber": "Д-2024-001",
  "status": "active"
}
```

**GET /students/:id** — карточка целевика с документами и успеваемостью

**PUT /students/:id** — обновление карточки

**DELETE /students/:id** — удаление (soft delete)

**POST /students/:id/documents** — загрузка документа
- Multipart form: `file` (PDF, max 10MB), `type` (contract|order|grade)
- Response: `{ id, url, type, uploadedAt }`

### Certifications (Аттестации)

**GET /certifications** — график аттестаций
- Query: `?quarter=2026-Q2&status=planned`

**POST /certifications** — создание аттестации
```json
{
  "studentId": "uuid",
  "date": "2026-08-15",
  "examiners": ["uuid1", "uuid2"],
  "subject": "Математический анализ"
}
```

**POST /certifications/:id/results** — загрузка результатов
```json
{
  "score": 85,
  "grade": "отлично",
  "comments": "Подтверждён уровень B2",
  "documentUrl": "s3://bucket/vedomost.pdf"
}
```

### Qualifications (Профиль квалификаций)

**GET /employees/:id/qualifications** — профиль сотрудника
- Response: `{ skills: Skill[], certificates: Certificate[], courses: Course[] }`

**POST /employees/:id/certificates** — загрузка сертификата
```json
{
  "title": "AWS Solutions Architect",
  "issuedBy": "Amazon",
  "issuedDate": "2026-01-15",
  "expiryDate": "2029-01-15",
  "file": "base64-encoded-pdf"
}
```

**POST /certificates/validate** — валидация через реестр Минтруда
```json
{
  "registryNumber": "78-ПК-2024-001"
}
```
Response: `{ valid: boolean, details: string }`

### Dashboard

**GET /dashboard/team-load** — загрузка команды
- Response: `{ projects: { name, hoursAllocated, hoursSpent, percentage }[] }`

**GET /dashboard/skill-gaps** — тепловая карта квалификационных гэпов
- Response: `{ matrix: { skill, level, employees: { name, gap }[] }[] }`

**GET /dashboard/report** — PDF отчёт (download)

### Admin

| Method | Path | Description |
|--------|------|-------------|
| GET | /admin/users | Список пользователей |
| POST | /admin/users | Создание пользователя |
| PUT | /admin/users/:id | Редактирование ролей |
| DELETE | /admin/users/:id | Блокировка |
| GET | /admin/audit-log | Лог действий с пагинацией |

## Data Model (упрощённо)

```
students: id, last_name, first_name, middle_name, university, course,
          contract_number, status, created_at, updated_at, deleted_at

documents: id, student_id, type, s3_url, uploaded_at

certifications: id, student_id, date, subject, score, grade,
                examiners[], status, created_at

employee_skills: id, employee_id, skill_name, level, verified_by, verified_at

certificates: id, employee_id, title, issuer, issued_date, expiry_date,
              registry_number, validated, s3_url

audit_log: id, user_id, action, entity_type, entity_id, old_value,
           new_value, ip_address, created_at
```

## Error Format

```json
{
  "error": "Краткое описание",
  "code": "VALIDATION_ERROR",
  "details": { "field": "email", "message": "некорректный формат" }
}
```
