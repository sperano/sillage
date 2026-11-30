import { expect, test } from 'vitest';
import type { Root } from './model';
import { rootLabel, rootName, rootSegments, sameRoot } from './roots';

const task: Root = { task: { instance: 'vikunja.example.com', id: 102 } };
const build: Root = { kelos: { cluster: 'cluster-a', namespace: 'agents', name: 'img-widgets-1' } };

test('sameRoot compares every part of the key', () => {
	expect(sameRoot(task, { task: { instance: 'vikunja.example.com', id: 102 } })).toBe(true);
	expect(sameRoot(task, { task: { instance: 'vikunja.example.com', id: 103 } })).toBe(false);
	expect(sameRoot(task, { task: { instance: 'other.example.com', id: 102 } })).toBe(false);
});

test('rootLabel names the task', () => {
	expect(rootLabel(task)).toBe('task 102 on vikunja.example.com');
});

test('rootSegments encodes each part', () => {
	expect(rootSegments(task)).toBe('/task/vikunja.example.com/102');
});

test('rootName names the task without its instance', () => {
	expect(rootName(task)).toBe('task 102');
});

test('sameRoot compares a Kelos Task by every part of its key, and never to a task', () => {
	const key = { cluster: 'cluster-a', namespace: 'agents', name: 'img-widgets-1' };
	expect(sameRoot(build, { kelos: { ...key } })).toBe(true);
	expect(sameRoot(build, { kelos: { ...key, cluster: 'cluster-b' } })).toBe(false);
	expect(sameRoot(build, { kelos: { ...key, namespace: 'builds' } })).toBe(false);
	expect(sameRoot(build, { kelos: { ...key, name: 'img-widgets-2' } })).toBe(false);
	expect(sameRoot(build, task)).toBe(false);
	expect(sameRoot(task, build)).toBe(false);
});

test('a Kelos Task root is named by its Task, labelled with its cluster and namespace', () => {
	expect(rootName(build)).toBe('Kelos Task img-widgets-1');
	expect(rootLabel(build)).toBe('Kelos Task img-widgets-1 in cluster-a/agents');
});

test("a Kelos Task root's segments encode each part", () => {
	expect(rootSegments(build)).toBe('/kelos/cluster-a/agents/img-widgets-1');
	expect(rootSegments({ kelos: { cluster: 'a/b', namespace: 'agents', name: 'x' } })).toBe(
		'/kelos/a%2Fb/agents/x'
	);
});
