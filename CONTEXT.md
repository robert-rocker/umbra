# Umbra

One developer environment across Linux, WSL, macOS and Windows: the environment engine and its themes, the AI-Standard for coding Agents, the Reminder Bridge, and the Orchestrator that takes Tickets from JIRA to a commit through gated, human-approved steps.

## Language

### Environment

**Mode**:
Whether this environment is used for work or for personal projects; exactly one Mode holds per environment, and it decides which Agents and accounts may be used. Umbra records it once; only a Mode change (`umbra mode set`), which shows what changes first, alters it.
_Avoid_: profile, context

### Reminders

**Reminder Bridge**:
The link between AnyType and Google Tasks that brings the operator's personal reminders to phone and PC.
_Avoid_: notifier, assistant, sync

### Agents

**Agent**:
A coding CLI that Umbra drives or configures, such as Claude Code, GitHub Copilot or Antigravity.
_Avoid_: LLM, model, provider, assistant

**Primary Agent**:
The Agent configured as the main one for this environment.
_Avoid_: default agent

**Profile**:
A named choice of Agent, model, effort and permission settings.
_Avoid_: preset, config

**Agent Adapter**:
The single interface through which the Orchestrator runs any Agent, with one implementation per Agent.
_Avoid_: LLM adapter, provider client

### Orchestrator

**Orchestrator**:
The system that takes Tickets from JIRA to a commit; it is made of the Scout and the Coder.
_Avoid_: multi-agent system, pipeline

**Ticket**:
A JIRA issue that the Orchestrator may work on.
_Avoid_: task, issue, story

**Acceptance Criteria**:
The conditions a Ticket's change must meet, taken from the Ticket's dedicated field or, failing that, from its description.
_Avoid_: requirements, AC

**Active Project**:
A repository the operator has declared the Orchestrator may change, together with the hints used to recognise Tickets that belong to it.
_Avoid_: repo, target

**Scout**:
The part of the Orchestrator that finds Tickets in JIRA and Claims them.
_Avoid_: poller, Scout agent

**Claim**:
The Scout assigning a Ticket to the operator, and saying so on the Ticket, so that the Coder may work on it.
_Avoid_: pick up, grab

**Coder**:
The part of the Orchestrator that takes a Claimed Ticket through the Gates to a commit.
_Avoid_: Coder agent, executor

**Gate**:
One of the four ordered stages of the Coder (Identification, Grill Session, Planning, Verification); a Gate is passed only when its exit condition holds.
_Avoid_: step, phase, stage

**Run**:
One attempt of the Coder on one Ticket; a Ticket may have several Runs over time, but at most one active.
_Avoid_: job, thread, execution

**Blocked**:
The state of a Run that cannot go on without the operator, because a Gate's retry limit was reached.
_Avoid_: failed, stuck

**Attention Event**:
A record that a Run is waiting for the operator, such as a pending Grill Session or Plan Approval.
_Avoid_: alert, notification

**Grill Session**:
The Gate in which the Coder pauses and asks the operator the questions it cannot answer from the Ticket and the code; it may repeat after Identification re-evaluates the answers.
_Avoid_: clarification, Q&A

**Plan Approval**:
The pause after Planning in which the operator approves, rejects or asks for changes to the plan before any code is written.
_Avoid_: review, sign-off
