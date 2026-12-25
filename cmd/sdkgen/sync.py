"""Refresh public documentation snapshots without touching generated Go files."""
import json
import subprocess
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]


def get(path, **params):
    url = 'https://open-api.pinduoduo.com/pop/' + path
    command = ['curl', '-fsS', '--max-time', '20', '--retry', '2', url]
    if params or path.startswith('message/'):
        command += ['-H', 'Content-Type: application/json', '-d', json.dumps(params)]
    response = json.loads(subprocess.check_output(command))
    if not response.get('success'):
        raise ValueError(f'Failed to read {path}: {response.get("errorMsg")}')
    return response['result']


def catalog(prefix, endpoint, pool):
    groups = get(prefix + '/category/list')
    def items(group):
        return get(prefix + endpoint, id=group['id'])['docList']
    result = {}
    for group, docs in zip(groups, pool.map(items, groups)):
        for doc in docs or []:
            key = doc['id']
            if key in result:
                raise ValueError(f'Duplicate ID: {key}')
            result[key] = (group['id'], doc)
    if not result:
        raise ValueError(f'Empty {prefix} catalog')
    return {str(g['id']): g['name'] for g in groups}, result


def message(item):
    key, (category, doc) = item
    detail = get('message/doc/info/get', id=key)
    if detail['messageDoc']['messageName'] != doc['messageName']:
        raise ValueError(f'Mismatched message ID: {key}')
    fields = [{k: f[k] for k in ('paramName', 'paramType', 'paramDesc', 'id', 'parentId')}
              for f in detail['responseParamList']]
    return doc['messageName'], dict(id=key, category=category, description=doc['description'], fields=fields)


def main():
    with ThreadPoolExecutor(max_workers=4) as pool:
        groups, apis = catalog('doc', '/info/list/byCat', pool)
        messages, docs = catalog('message/doc', '/list/by/cat', pool)
        events = dict(pool.map(message, docs.items()))
    if len(events) != len(docs):
        raise ValueError('Duplicate message names')
    data = dict(categories=groups, messageCategories=messages, messages=events,
                apis={key: dict(category=cat, name=d['apiName'], updated=d.get('updatedAt'))
                      for key, (cat, d) in apis.items()})
    target = ROOT / 'resources/official.json'
    temp = target.with_suffix('.tmp')
    temp.write_text(json.dumps(data, ensure_ascii=False, indent=2, sort_keys=True) + '\n', encoding='utf-8')
    temp.replace(target)
    print(f'{len(apis)} APIs, {len(events)} messages')


if __name__ == '__main__':
    main()
