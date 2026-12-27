# Валидация GitHub Project · Sprint 00.1

Объект проверки: маршрутизация [доски Emberbound Arena](https://github.com/ice-rider/emberbound-arena/projects) и закрытие задач через PR в `develop`. Дата: 27 декабря 2026 г., UTC. Исполнитель: PD-01. Это аудит процесса, а не прогон игровых тестов.

## Контрольные случаи

| Проверка | Действие | Фактический результат |
|---|---|---|
| Поставка задачи | [PR #19](https://github.com/ice-rider/emberbound-arena/pull/19) содержал отдельную строку `Closes #7`. Проверка [Pull request policy](https://github.com/ice-rider/emberbound-arena/actions/runs/52176806756) успешна на `6857229`. После независимого ревью PR влит в `develop`, merge-коммит `d8546aa`. | [Issue #7](https://github.com/ice-rider/emberbound-arena/issues/7) закрыт в 21:53:08Z. Журнал задачи фиксирует In Progress и In Review; координатор отдельно запросил Projects V2 через GraphQL и получил **Done**. Это именно статус задачи, а не только состояние PR. |
| Отказ от поставки, зелёный CI | Создан отдельный [контрольный PR #24](https://github.com/ice-rider/emberbound-arena/pull/24) в ту же ветку, с `Closes #8` и одним временным файлом. [Политика PR](https://github.com/ice-rider/emberbound-arena/actions/runs/52177296881) успешна. PR закрыт без слияния в 21:55:21Z. | API: PR **closed**, **merged=false**. Сразу после закрытия [Issue #8](https://github.com/ice-rider/emberbound-arena/issues/8) оставался **OPEN**; независимая проверка GraphQL: статус задачи **In Progress**, не Done. Временный файл не попадал в develop, баллы за контрольный PR не начислялись. |

Это точечные наблюдения. При последующем слиянии **основного** PR по #8 состояние задачи закономерно изменится. Приёмка процесса не означает, что отдельный администратор технически лишён возможности вручную закрыть задачу или обойти защиту. Проверка политики PR не заменяет unit-/integration-тесты приложения.

## Что показывают представления

Координатор проверил иерархию и поля Projects V2 отдельно от состояний Issues. Зафиксирован срез из **18 элементов**: [#1](https://github.com/ice-rider/emberbound-arena/issues/1) → три блока [#2](https://github.com/ice-rider/emberbound-arena/issues/2), [#3](https://github.com/ice-rider/emberbound-arena/issues/3), [#4](https://github.com/ice-rider/emberbound-arena/issues/4) → соответственно 6, 5 и 3 истории. Это настоящие sub-issues, а не текстовые чекбоксы.

- **Kanban**: этапы Backlog → Ready → In Progress → In Review → Done, плюс отдельный Blocked. Перенос в In Review означает передачу на ревью, а не завершение.
- **Backlog**, **Current Sprint**, **Agent Metrics**, **Roadmap**: отдельные представления одного Project. Поля: Story Points (число), Agent ID, Phase, Sprint, Discipline и Status. Аккаунт-исполнитель — `ice-rider`; исполнителя внутри команды различают по Agent ID и журналу задачи.
- Полоса прогресса родителя отражает закрытие непосредственных sub-issues, а не сумму баллов и не процент всей вложенной работы. Для оценки velocity суммировать Story Points только у листовых историй, не добавлять родителей, PR или контрольные прогоны.

## Как повторить

1. На листовой задаче с оценкой и назначением `ice-rider` выбрать Ready. Перед началом зафиксировать In Progress, время UTC и Agent ID в журнале; передать на In Review при открытии поставочного PR.
2. Указать в описании PR отдельной строкой `Closes #N`. Для этого GitFlow договорённость — интеграционная ветка `develop` является веткой по умолчанию. При смене default branch заново проверить нативное закрытие.
3. Для отрицательного контроля закрыть проверочный PR без слияния. Запросить состояние PR, Issue и поле Status именно элемента Issue; оно не должно стать Done.
4. Для поставки проверить CI на актуальном head SHA, провести независимую проверку и только затем слить. Убедиться, что Issue CLOSED и поле Status равно Done. Не помечать задачу выполненной вручную для получения ожидаемого результата.
