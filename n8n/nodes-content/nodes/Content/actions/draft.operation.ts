import {
	NodeOperationError,
	type IDataObject,
	type IExecuteFunctions,
	type INodeExecutionData,
	type INodeProperties,
} from 'n8n-workflow';

import { asRecords, contentRequest } from '../transport/request';

export const draftDescription: INodeProperties[] = [
	{
		displayName: 'Operation',
		name: 'operation',
		type: 'options',
		noDataExpression: true,
		displayOptions: { show: { resource: ['draft'] } },
		options: [
			{ name: 'Create', value: 'create', action: 'Create a draft' },
			{ name: 'Delete', value: 'delete', action: 'Delete a draft' },
			{ name: 'Get', value: 'get', action: 'Get a draft' },
			{ name: 'Get Many', value: 'getMany', action: 'Get many drafts' },
			{ name: 'Update', value: 'update', action: 'Update a draft' },
		],
		default: 'getMany',
	},
	{
		displayName: 'Draft ID',
		name: 'draftId',
		type: 'string',
		default: '',
		required: true,
		displayOptions: { show: { resource: ['draft'], operation: ['get', 'update', 'delete'] } },
	},
	{
		displayName: 'Title',
		name: 'title',
		type: 'string',
		default: '',
		displayOptions: { show: { resource: ['draft'], operation: ['create', 'update'] } },
	},
	{
		displayName: 'Body',
		name: 'body',
		type: 'string',
		typeOptions: { rows: 4 },
		default: '',
		displayOptions: { show: { resource: ['draft'], operation: ['create', 'update'] } },
	},
	{
		displayName: 'Platforms',
		name: 'platforms',
		type: 'string',
		default: '',
		placeholder: 'instagram:acc_123, x:acc_456',
		description: 'Comma-separated platform:accountId targets',
		displayOptions: { show: { resource: ['draft'], operation: ['create', 'update'] } },
	},
	{
		displayName: 'Status',
		name: 'status',
		type: 'options',
		options: [
			{ name: 'Any', value: '' },
			{ name: 'Approved', value: 'approved' },
			{ name: 'Draft', value: 'draft' },
			{ name: 'Failed', value: 'failed' },
			{ name: 'Published', value: 'published' },
			{ name: 'Scheduled', value: 'scheduled' },
		],
		default: '',
		displayOptions: { show: { resource: ['draft'], operation: ['getMany', 'update'] } },
	},
	{
		displayName: 'Return All',
		name: 'returnAll',
		type: 'boolean',
		default: false,
		description: 'Whether to return all results or only up to a given limit',
		displayOptions: { show: { resource: ['draft'], operation: ['getMany'] } },
	},
	{
		displayName: 'Limit',
		name: 'limit',
		type: 'number',
		typeOptions: { minValue: 1 },
		default: 50,
		description: 'Max number of results to return',
		displayOptions: { show: { resource: ['draft'], operation: ['getMany'], returnAll: [false] } },
	},
];

function splitList(value: string): string[] {
	return value
		.split(',')
		.map((part) => part.trim())
		.filter((part) => part.length > 0);
}

function toItem(json: IDataObject, itemIndex: number): INodeExecutionData {
	return { json, pairedItem: { item: itemIndex } };
}

export async function runDraftOperation(
	this: IExecuteFunctions,
	itemIndex: number,
	operation: string,
): Promise<INodeExecutionData[]> {
	switch (operation) {
		case 'create': {
			const body: IDataObject = {
				title: this.getNodeParameter('title', itemIndex, '') as string,
				body: this.getNodeParameter('body', itemIndex, '') as string,
				platforms: splitList(this.getNodeParameter('platforms', itemIndex, '') as string),
			};
			const created = await contentRequest.call(this, { method: 'POST', path: '/v1/drafts', body });
			return asRecords(created).map((json) => toItem(json, itemIndex));
		}
		case 'get': {
			const draftId = this.getNodeParameter('draftId', itemIndex) as string;
			const draft = await contentRequest.call(this, { method: 'GET', path: `/v1/drafts/${encodeURIComponent(draftId)}` });
			return asRecords(draft).map((json) => toItem(json, itemIndex));
		}
		case 'getMany': {
			const returnAll = this.getNodeParameter('returnAll', itemIndex, false) as boolean;
			const limit = this.getNodeParameter('limit', itemIndex, 50) as number;
			const status = this.getNodeParameter('status', itemIndex, '') as string;
			const qs: IDataObject = {};
			if (status) qs.status = status;
			const response = await contentRequest.call(this, { method: 'GET', path: '/v1/drafts', qs });
			const records = asRecords(response);
			const selected = returnAll ? records : records.slice(0, limit);
			return selected.map((json) => toItem(json, itemIndex));
		}
		case 'update': {
			const draftId = this.getNodeParameter('draftId', itemIndex) as string;
			const body: IDataObject = {};
			const title = this.getNodeParameter('title', itemIndex, '') as string;
			const draftBody = this.getNodeParameter('body', itemIndex, '') as string;
			const platforms = this.getNodeParameter('platforms', itemIndex, '') as string;
			const status = this.getNodeParameter('status', itemIndex, '') as string;
			if (title) body.title = title;
			if (draftBody) body.body = draftBody;
			if (platforms) body.platforms = splitList(platforms);
			if (status) body.status = status;
			const updated = await contentRequest.call(this, {
				method: 'PATCH',
				path: `/v1/drafts/${encodeURIComponent(draftId)}`,
				body,
			});
			return asRecords(updated).map((json) => toItem(json, itemIndex));
		}
		case 'delete': {
			const draftId = this.getNodeParameter('draftId', itemIndex) as string;
			const deleted = await contentRequest.call(this, { method: 'DELETE', path: `/v1/drafts/${encodeURIComponent(draftId)}` });
			return asRecords(deleted).map((json) => toItem(json, itemIndex));
		}
		default:
			throw new NodeOperationError(this.getNode(), `Unknown draft operation: ${operation}`, { itemIndex });
	}
}
