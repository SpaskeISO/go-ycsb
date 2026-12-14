rm -rf ./data 
rm -rf ./logs

for db in mysql mysql8 mariadb tidb
do
    ./bench.sh load ${db}
    ./bench.sh run ${db}
done

./clear.sh
