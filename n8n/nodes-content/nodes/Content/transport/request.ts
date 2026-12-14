import {
	NodeApiError,
	NodeOperationError,
	type IDataObject,
	type IExecuteFunctions,
	type IHttpRequestMethods,
	type IHttpRequestOptions,
	type INode,
} from 'n8n-workflow';

export interface ContentRequest {
	method: IHttpRequestMethods;
	path: string;
	qs?: IDataObject;
	body?: IDataObject;
}

interface ContentCredentials {
	baseUrl: string;
	password: string;
}

// contentRequest calls smc-serve with the shared password and maps failures to
// n8n's NodeApiError, keeping the service's own message and hint intact.
export async function contentRequest(this: IExecuteFunctions, request: ContentRequest): Promise<unknown> {
	const credentials = (await this.getCredentials('contentApi')) as unknown as ContentCredentials;
	const baseUrl = credentials.baseUrl.replace(/\/+$/, '');
	const options: IHttpRequestOptions = {
		method: request.method,
		url: `${baseUrl}${request.path}`,
		json: true,
	};
	if (request.qs) options.qs = request.qs;
	if (request.body) options.body = request.body;
	try {
		return await this.helpers.httpRequestWithAuthentication.call(this, 'contentApi', options);
	} catch (error) {
		throw new NodeApiError(this.getNode(), error as never, { message: 'Content API request failed' });
	}
}

export function asRecord(value: unknown): IDataObject {
	return value && typeof value === 'object' && !Array.isArray(value) ? (value as IDataObject) : {};
}

// rethrow keeps an already-mapped n8n error intact and wraps anything else, so
// the UI always shows an actionable message instead of a raw exception.
export function rethrow(error: unknown, node: INode, itemIndex: number): never {
	if (error instanceof NodeApiError || error instanceof NodeOperationError) throw error;
	throw new NodeOperationError(node, error as Error, { itemIndex });
}

export function asRecords(value: unknown): IDataObject[] {
	return Array.isArray(value) ? value.map(asRecord) : [asRecord(value)];
}
