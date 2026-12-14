import {
	NodeOperationError,
	type IDataObject,
	type IExecuteFunctions,
	type INodeExecutionData,
	type INodeProperties,
} from 'n8n-workflow';

import { asRecord, asRecords, contentRequest } from '../transport/request';

export const postDescription: INodeProperties[] = [
	{
		displayName: 'Operation',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['post'] } },
		options: [
			{ name: 'Create', value: 'create', action: 'Create a post' },
			{ name: 'Delete', value: 'delete', action: 'Delete a post' },
			{ name: 'Get', value: 'get', action: 'Get a post' },
			{ name: 'Get Many', value: 'getMany', action: 'Get many posts' },
			{ name: 'Retry', value: 'retry', action: 'Retry a post' },
		],
		default: 'getMany',
	},
	{
		displayName: 'Post ID',
		name: 'postId',
		type: 'string',
		default: '',
		required: true,
		displayOptions: { show: { resource: ['post'], operation: ['get', 'delete', 'retry'] } },
	},
	{
		displayName: 'Body (JSON)',
		name: 'jsonBody',
		type: 'json',
		default: '{}',
		required: true,
		description: 'The Zernio post payload, sent verbatim: platforms, scheduledFor, timezone, mediaItems, title',
		displayOptions: { show: { resource: ['post'], operation: ['create'] } },
	},
	{
		displayName: 'Idempotency Key',
		name: 'idempotencyKey',
		type: 'string',
		default: '',
		description: 'Optional Idempotency-Key header, so a retry of this node cannot post twice',
		displayOptions: { show: { resource: ['post'], operation: ['create'] } },
	},
	{
		displayName: 'Status',
		name: 'status',
		type: 'string',
		default: '',
		placeholder: 'scheduled',
		displayOptions: { show: { resource: ['post'], operation: ['getMany'] } },
	},
	{
		displayName: 'Return All',
		name: 'returnAll',
		type: 'boolean',
		default: false,
		description: 'Whether to return all results or only up to a given limit',
		displayOptions: { show: { resource: ['post'], operation: ['getMany'] } },
	},
	{
		displayName: 'Limit',
		name: 'limit',
		type: 'number',
		typeOptions: { minValue: 1, maxValue: 100 },
		default: 50,
		description: 'Max number of results to return',
		displayOptions: { show: { resource: ['post'], operation: ['getMany'], returnAll: [false] } },
	},
];

function toItem(json: IDataObject, itemIndex: number): INodeExecutionData {
	return { json, pairedItem: { item: itemIndex } };
}

function pageRecords(value: unknown): IDataObject[] {
	const page = asRecord(value);
	if (Array.isArray(page.data)) return page.data.map(asRecord);
	return asRecords(value);
}

function nextCursor(value: unknown): string | null {
	const pagination = asRecord(asRecord(value).pagination);
	const cursor = pagination.nextCursor;
	return typeof cursor === 'string' && cursor.length > 0 ? cursor : null;
}

export async function runPostOperation(
	this: IExecuteFunctions,
	itemIndex: number,
	operation: string,
): Promise<INodeExecutionData[]> {
	switch (operation) {
		case 'create': {
			const raw = this.getNodeParameter('jsonBody', itemIndex, '{}') as string;
			let body: IDataObject;
			try {
				body = JSON.parse(raw) as IDataObject;
			} catch {
				throw new NodeOperationError(this.getNode(), 'Body (JSON) is not valid JSON', { itemIndex });
			}
			const idempotencyKey = this.getNodeParameter('idempotencyKey', itemIndex, '') as string;
			const qs: IDataObject = {};
			if (idempotencyKey) qs['Idempotency-Key'] = idempotencyKey;
			const created = await contentRequest.call(this, { method: 'POST', path: '/v1/posts', body, qs });
			return asRecords(created).map((json) => toItem(json, itemIndex));
		}
		case 'get': {
			const postId = this.getNodeParameter('postId', itemIndex) as string;
			const post = await contentRequest.call(this, { method: 'GET', path: `/v1/posts/${encodeURIComponent(postId)}` });
			return asRecords(post).map((json) => toItem(json, itemIndex));
		}
		case 'getMany': {
			const returnAll = this.getNodeParameter('returnAll', itemIndex, false) as boolean;
			const limit = this.getNodeParameter('limit', itemIndex, 25) as number;
			const status = this.getNodeParameter('status', itemIndex, '') as string;
			const out: INodeExecutionData[] = [];
			let cursor: string | null = null;
			do {
				const qs: IDataObject = { limit: returnAll ? 100 : limit };
				if (status) qs.status = status;
				if (cursor) qs.cursor = cursor;
				const response = await contentRequest.call(this, { method: 'GET', path: '/v1/posts', qs });
				for (const json of pageRecords(response)) out.push(toItem(json, itemIndex));
				cursor = returnAll ? nextCursor(response) : null;
			} while (returnAll && cursor !== null);
			return out;
		}
		case 'delete': {
			const postId = this.getNodeParameter('postId', itemIndex) as string;
			const deleted = await contentRequest.call(this, { method: 'DELETE', path: `/v1/posts/${encodeURIComponent(postId)}` });
			return asRecords(deleted).map((json) => toItem(json, itemIndex));
		}
		case 'retry': {
			const postId = this.getNodeParameter('postId', itemIndex) as string;
			const retried = await contentRequest.call(this, { method: 'POST', path: `/v1/posts/${encodeURIComponent(postId)}/retries` });
			return asRecords(retried).map((json) => toItem(json, itemIndex));
		}
		default:
			throw new NodeOperationError(this.getNode(), `Unknown post operation: ${operation}`, { itemIndex });
	}
}
